package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/crypto"
)

// TestCluster recorre el camino completo: un servidor de Zek de verdad, un
// clúster de verdad y el operador instalado con sus manifiestos. Lo lanza
// deploy/kubernetes/e2e.sh.
func TestCluster(t *testing.T) {
	if os.Getenv("ZEK_E2E_SERVER") == "" {
		t.Skip("necesita un clúster: make e2e-operator")
	}
	z := newAdmin(t)
	z.save("HOST", "db.interna")
	z.save("DATABASE_URL", "postgres://${{HOST}}/uno")
	id, token := z.serviceToken()

	apply(t, `
apiVersion: v1
kind: Secret
metadata: { name: zek }
stringData:
  server: `+z.server+`
  token: `+token+`
  ca.crt: `+string(must(json.Marshal(string(z.ca))))+`
---
apiVersion: zek.dgtovar24.github.io/v1alpha1
kind: ZekSecret
metadata: { name: app }
spec:
  credentialsSecret: zek
  refreshInterval: 10s
  restart:
    - { kind: Deployment, name: web }
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: web }
spec:
  selector: { matchLabels: { app: web } }
  template:
    metadata: { labels: { app: web } }
    spec:
      terminationGracePeriodSeconds: 0
      containers:
        - name: web
          image: `+os.Getenv("ZEK_E2E_IMAGE")+`
          imagePullPolicy: Never
          command: [sleep, infinity]
          envFrom: [{ secretRef: { name: app } }]
`)
	inPod := func(want string) func() bool {
		return func() bool {
			out, err := kubectl("", "exec", "deployment/web", "--", "printenv", "DATABASE_URL")
			return err == nil && strings.TrimSpace(out) == want
		}
	}
	eventually(t, "el pod recibe el secreto", inPod("postgres://db.interna/uno"))

	z.save("DATABASE_URL", "postgres://${{HOST}}/dos")
	eventually(t, "el pod se reinicia con el valor nuevo", inPod("postgres://db.interna/dos"))

	time.Sleep(25 * time.Second) // al menos dos consultas más, sin cambios
	if n := z.reads(); n != 2 {
		t.Errorf("la auditoría tiene %d lecturas del operador; se esperaban 2", n)
	}

	pod := func() string { return must(kubectl("", "get", "pods", "-l", "app=web", "-o", "name")) }
	before := pod()
	z.rotate()
	eventually(t, "el mismo token abre la clave nueva", func() bool { return z.reads() == 3 })
	time.Sleep(3 * time.Second)
	if after := pod(); after != before {
		t.Errorf("rotar la clave sin cambiar valores no debe reiniciar nada: %s, %s", before, after)
	}
	z.save("DATABASE_URL", "postgres://${{HOST}}/tres")
	eventually(t, "llega un cambio hecho después de rotar", inPod("postgres://db.interna/tres"))

	z.ok("DELETE", z.project+"/tokens/"+id, nil)
	reason := func(want string) func() bool {
		return func() bool {
			out, _ := kubectl("", "get", "zeksecret", "app", "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].reason}`)
			return out == want
		}
	}
	eventually(t, "avisa de que el token no vale", reason("TokenRejected"))
	if !inPod("postgres://db.interna/tres")() {
		t.Error("revocar el token no debe afectar a lo que ya funciona")
	}
	if out, _ := kubectl("", "get", "events"); !strings.Contains(out, "TokenRejected") {
		t.Errorf("falta el evento:\n%s", out)
	}

	if out, err := kubectl("", "delete", "zeksecret", "app"); err != nil {
		t.Fatal(out)
	}
	eventually(t, "Kubernetes borra el Secret", func() bool {
		out, err := kubectl("", "get", "secret", "app")
		return err != nil && strings.Contains(out, "NotFound")
	})
}

// ----------------------------------------------------------------- Kubernetes

func kubectl(stdin string, args ...string) (string, error) {
	cmd := exec.Command("kubectl", args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func apply(t *testing.T, manifest string) {
	t.Helper()
	if out, err := kubectl(manifest, "apply", "-f", "-"); err != nil {
		t.Fatal(out)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		if ok() {
			t.Log("✓", what)
			return
		}
	}
	out, _ := kubectl("", "describe", "zeksecret,pods")
	t.Fatalf("no llega: %s\n%s", what, out)
}

// ------------------------------------------------------------------------ Zek

// admin hace lo que haría la web: genera las claves y cifra.
type admin struct {
	t       *testing.T
	server  string
	ca      []byte
	http    *http.Client
	session string
	org     string
	project string
	ref     crypto.EnvRef
	key     []byte
	id      *crypto.Identity
	user    uuid.UUID
	token   *crypto.Token
	tokenID string
	saved   []savedSecret // todo lo guardado, para volver a cifrarlo al rotar
}

type savedSecret struct {
	id     uuid.UUID
	number uint32
	secret crypto.Secret
}

func newAdmin(t *testing.T) *admin {
	z := &admin{t: t, server: os.Getenv("ZEK_E2E_SERVER"), ca: must(os.ReadFile(os.Getenv("ZEK_E2E_CA"))), key: crypto.Random(32)}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(z.ca)
	z.http = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, os.Getenv("ZEK_E2E_ADDR"))
		}}}

	id, name := crypto.NewIdentity(), "ana"
	pub := id.Public()
	z.session = z.ok("POST", "/auth/bootstrap", map[string]any{"token": os.Getenv("ZEK_E2E_TOKEN"), "org_name": "Pruebas", "user": map[string]any{
		"username": name, "display_name": "Ana", "client_salt": crypto.Random(32), "kdf": crypto.KDF{MemoryKiB: 65536, Iterations: 3, Parallelism: 1},
		"auth_secret": crypto.Random(32), "wrapped_keys": id.SealIdentity(crypto.Random(32), name), "recovery_keys": crypto.Random(92),
		"enc_public_key": pub.Enc, "sign_public_key": pub.Sign, "identity_signature": id.Sign(crypto.IdentityMessage(pub, name)),
	}})["token"].(string)
	me := z.ok("GET", "/me", nil)
	user := uuid.MustParse(me["id"].(string))
	z.org = "/orgs/" + me["orgs"].([]any)[0].(map[string]any)["id"].(string)
	z.id, z.user = id, user
	z.ref = crypto.EnvRef{Org: uuid.MustParse(strings.TrimPrefix(z.org, "/orgs/")), Project: uuid.Must(uuid.NewV7()), Env: uuid.Must(uuid.NewV7()), KeyVersion: 1}
	z.project = z.org + "/projects/" + z.ref.Project.String()
	e, sig, err := id.WrapEnvKey(z.key, z.ref, user, pub.Enc)
	if err != nil {
		t.Fatal(err)
	}
	z.ok("POST", z.org+"/projects", map[string]any{"id": z.ref.Project, "name": "tienda", "environments": []any{map[string]any{
		"id": z.ref.Env, "name": "Producción", "slug": "prod", "wrap": map[string]any{"environment_id": z.ref.Env, "user_id": user, "ephemeral_key": e.EphemeralKey, "ciphertext": e.Ciphertext, "signature": sig},
	}}})
	return z
}

func (z *admin) ok(method, path string, in any) map[string]any {
	z.t.Helper()
	req := must(http.NewRequest(method, z.server+"/api/v1"+path, bytes.NewReader(must(json.Marshal(in)))))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Zek-Client", "cli")
	req.Header.Set("X-Zek-Api", "2")
	if z.session != "" {
		req.Header.Set("Authorization", "Bearer "+z.session)
	}
	res, err := z.http.Do(req)
	if err != nil {
		z.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw := must(io.ReadAll(res.Body))
	if res.StatusCode > 299 {
		z.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// save crea el secreto o, si ya existe, guarda una versión más.
func (z *admin) save(name, value string) {
	z.t.Helper()
	v, op := savedSecret{uuid.Must(uuid.NewV7()), 1, crypto.Secret{Key: name, Value: value, Tags: []string{}}}, "create"
	for _, old := range z.saved {
		if old.secret.Key == name {
			v.id, v.number, op = old.id, old.number+1, "update"
		}
	}
	change := map[string]any{"id": v.id, "ciphertext": must(z.ref.SealSecret(z.key, v.id, v.number, v.secret))}
	if op == "update" {
		change["version"] = v.number
	}
	z.ok("POST", fmt.Sprintf("%s/environments/%s/secrets", z.project, z.ref.Env), map[string]any{"key_version": z.ref.KeyVersion, op: []any{change}})
	z.saved = append(z.saved, v)
}

func (z *admin) serviceToken() (id, token string) {
	z.t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	t := &crypto.Token{PublicID: strings.ReplaceAll(uuid.NewString(), "-", ""), AuthSecret: enc(crypto.Random(32)), WrapKey: crypto.Random(32)}
	hash := sha256.Sum256([]byte(t.AuthSecret))
	out := z.ok("POST", z.project+"/tokens", map[string]any{"public_id": t.PublicID, "environment_id": z.ref.Env, "name": "clúster", "auth_hash": hash[:],
		"wrapped_key": t.SealEnvKey(z.key, z.ref), "key_version": z.ref.KeyVersion, "expires_in_days": 1,
		"enc_public_key": t.PublicKey(), "key_signature": z.id.Sign(z.ref.TokenKeyMessage(t.PublicKey(), t.PublicID))})
	z.token, z.tokenID = t, out["id"].(string)
	return z.tokenID, t.Bearer() + "." + enc(t.WrapKey)
}

// rotate cambia la clave del entorno y enlaza el Service Token con la nueva.
func (z *admin) rotate() {
	z.t.Helper()
	old := z.key
	z.key = crypto.Random(32)
	z.ref.KeyVersion++
	wrap, sig, err := z.id.WrapEnvKey(z.key, z.ref, z.user, z.id.Public().Enc)
	if err != nil {
		z.t.Fatal(err)
	}
	link := must(crypto.SealTokenLink(z.token.PublicKey(), old, z.key, z.ref, z.token.PublicID))
	secrets := []any{}
	for _, v := range z.saved {
		secrets = append(secrets, map[string]any{"id": v.id, "version": v.number, "ciphertext": must(z.ref.SealSecret(z.key, v.id, v.number, v.secret))})
	}
	z.ok("POST", fmt.Sprintf("%s/environments/%s/rotation", z.project, z.ref.Env), map[string]any{
		"environment_id": z.ref.Env, "key_version": z.ref.KeyVersion, "secrets": secrets,
		"wraps":  []any{map[string]any{"environment_id": z.ref.Env, "user_id": z.user, "ephemeral_key": wrap.EphemeralKey, "ciphertext": wrap.Ciphertext, "signature": sig}},
		"tokens": []any{map[string]any{"id": z.tokenID, "ephemeral_key": link.EphemeralKey, "ciphertext": link.Ciphertext}},
	})
}

// reads cuenta las lecturas que la auditoría atribuye al operador.
func (z *admin) reads() (n int) {
	for _, e := range z.ok("GET", z.org+"/audit", nil)["events"].([]any) {
		if raw := string(must(json.Marshal(e))); strings.Contains(raw, `"SECRET_READ"`) && strings.Contains(raw, "zek-operator/") {
			n++
		}
	}
	return n
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
