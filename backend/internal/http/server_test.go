package http

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/config"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

// Pruebas de integración contra PostgreSQL y Valkey reales (make test-backend).

type harness struct {
	t     *testing.T
	srv   *httptest.Server
	s     *Server
	admin *pgx.Conn // rol migrador, sin RLS
	appDB string
	ip    int
}

// La contraseña de zek_app es la de «make dev»: el rol es común a todas las bases.
func newHarness(t *testing.T) *harness {
	t.Helper()
	pg, vk := os.Getenv("ZEK_TEST_DATABASE_URL"), os.Getenv("ZEK_TEST_VALKEY_URL")
	if pg == "" || vk == "" {
		t.Skip("define ZEK_TEST_DATABASE_URL y ZEK_TEST_VALKEY_URL (make test-backend lo hace)")
	}
	ctx := t.Context()
	root, err := pgx.Connect(ctx, pg)
	must(t, err)
	name := fmt.Sprintf("zek_test_%d", time.Now().UnixNano())
	_, err = root.Exec(ctx, "CREATE DATABASE "+name)
	must(t, err)
	u, _ := url.Parse(pg)
	u.Path = "/" + name
	must(t, database.Migrate(ctx, u.String(), "dev"))
	admin, err := pgx.Connect(ctx, u.String())
	must(t, err)
	app := *u
	app.User = url.UserPassword("zek_app", "dev")
	store, err := database.Open(ctx, app.String())
	must(t, err)
	c, err := cache.Open(ctx, vk)
	must(t, err)
	pub, _ := url.Parse("https://zek.test")
	s, err := New(&config.Config{PublicURL: pub, ServerSecret: bytes.Repeat([]byte{7}, 32), WebDir: t.TempDir(), SessionIdle: time.Hour, SessionMax: 24 * time.Hour,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}, store, c, slog.New(slog.NewTextHandler(io.Discard, nil)))
	must(t, err)
	h := &harness{t: t, s: s, srv: httptest.NewServer(s.Handler()), admin: admin, appDB: app.String()}
	t.Cleanup(func() {
		h.srv.Close()
		store.Close()
		c.Close()
		_ = admin.Close(context.Background())
		_, _ = root.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		_ = root.Close(context.Background())
	})
	return h
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func rnd(n int) []byte { b := make([]byte, n); _, _ = rand.Read(b); return b }
func v7() uuid.UUID    { return uuid.Must(uuid.NewV7()) }

// person es un cliente con su identidad criptográfica. Los textos cifrados son
// aleatorios: el servidor no debe notar la diferencia.
type person struct {
	h      *harness
	id     uuid.UUID
	name   string
	ip     string
	sign   ed25519.PrivateKey
	enc    []byte
	secret []byte
	cookie string
	csrf   string
	bearer string
	org    string
}

type obj = map[string]any

func (h *harness) person(name string) *person {
	h.ip++
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	// IP única: los límites de frecuencia viven en un Valkey compartido.
	r := rnd(2)
	return &person{h: h, name: name + fmt.Sprintf("-%x", rnd(3)), ip: fmt.Sprintf("10.%d.%d.%d", r[0], r[1], h.ip), sign: priv, enc: rnd(32), secret: rnd(32)}
}

func (p *person) signPub() []byte { return p.sign.Public().(ed25519.PublicKey) }

func (p *person) sig(parts ...[]byte) []byte { return ed25519.Sign(p.sign, bytes.Join(parts, nil)) }

func (p *person) registration() obj {
	return obj{"username": p.name, "display_name": "Persona " + p.name, "client_salt": rnd(32), "kdf": obj{"memory_kib": 65536, "iterations": 3, "parallelism": 1},
		"auth_secret": p.secret, "wrapped_keys": rnd(92), "recovery_keys": rnd(92), "enc_public_key": p.enc, "sign_public_key": p.signPub(),
		"identity_signature": p.sig([]byte("zek-v1-identity\x00"), p.enc, p.signPub(), []byte(p.name))}
}

// call devuelve el código HTTP y el cuerpo.
func (p *person) call(method, path string, body any, edit ...func(*http.Request)) (int, obj) {
	p.h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		must(p.h.t, err)
		rd = bytes.NewReader(b)
	}
	r, err := http.NewRequest(method, p.h.srv.URL+"/api/v1"+strings.ReplaceAll(path, "{org}", p.org), rd)
	must(p.h.t, err)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", p.ip)
	if p.bearer != "" {
		r.Header.Set("Authorization", "Bearer "+p.bearer)
	} else if p.cookie != "" {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Cookie", sessionCookie+"="+p.cookie)
		r.Header.Set(csrfHeader, p.csrf)
	}
	for _, e := range edit {
		e(r)
	}
	res, err := http.DefaultClient.Do(r)
	must(p.h.t, err)
	defer func() { _ = res.Body.Close() }()
	for _, c := range res.Cookies() {
		if c.Name == sessionCookie {
			p.cookie = c.Value
		}
	}
	raw, _ := io.ReadAll(res.Body)
	out := obj{}
	if json.Unmarshal(raw, &out) != nil && len(raw) > 0 {
		var list []any
		if json.Unmarshal(raw, &list) == nil {
			out["list"] = list
		}
	}
	if v, ok := out["csrf"].(string); ok {
		p.csrf = v
	}
	return res.StatusCode, out
}

func (p *person) ok(method, path string, body any) obj {
	p.h.t.Helper()
	code, out := p.call(method, path, body)
	if code != 200 && code != 204 {
		p.h.t.Fatalf("%s %s → %d %v", method, path, code, out)
	}
	return out
}

func (p *person) fails(want int, code, method, path string, body any, edit ...func(*http.Request)) {
	p.h.t.Helper()
	got, out := p.call(method, path, body, edit...)
	if got != want || out["error"] != code {
		p.h.t.Fatalf("%s %s → %d %v; se esperaba %d %s", method, path, got, out, want, code)
	}
}

func (p *person) loadMe() obj {
	me := p.ok("GET", "/me", nil)
	p.id = uuid.MustParse(me["id"].(string))
	if orgs := me["orgs"].([]any); len(orgs) > 0 && p.org == "" {
		p.org = orgs[0].(obj)["id"].(string)
	}
	return me
}

func (h *harness) bootstrap() *person {
	token, err := h.s.NewBootstrapToken(h.t.Context())
	must(h.t, err)
	p := h.person("ana")
	p.ok("POST", "/auth/bootstrap", obj{"token": token, "org_name": "Acme", "user": p.registration()})
	p.loadMe()
	return p
}

func (p *person) wrap(project, env uuid.UUID, version int32, to *person) obj {
	eph, ct := rnd(32), rnd(60)
	return obj{"environment_id": env, "user_id": to.id, "ephemeral_key": eph, "ciphertext": ct,
		"signature": p.sig(domain.WrapAAD(uuid.MustParse(p.org), project, env, to.id, version), to.enc, eph, ct)}
}

func (p *person) token(project, env uuid.UUID, name, public string, hash []byte) obj {
	key := rnd(32)
	return obj{"public_id": public, "environment_id": env, "name": name, "can_write": false, "auth_hash": hash, "wrapped_key": rnd(60), "key_version": 1, "expires_in_days": 30,
		"enc_public_key": key, "key_signature": p.sig(domain.TokenKeyMessage(uuid.MustParse(p.org), project, env, key, public))}
}

func (p *person) project(slugs ...string) (uuid.UUID, []uuid.UUID) {
	p.h.t.Helper()
	id := v7()
	envs, ids := []obj{}, []uuid.UUID{}
	for _, slug := range slugs {
		e := v7()
		envs = append(envs, obj{"id": e, "name": slug, "slug": slug, "protected": slug == "prod", "wrap": p.wrap(id, e, 1, p)})
		ids = append(ids, e)
	}
	p.ok("POST", "/orgs/{org}/projects", obj{"id": id, "name": "API", "description": "", "environments": envs})
	return id, ids
}

func (p *person) invite(username string, extra obj) string {
	p.h.t.Helper()
	b := obj{"username": username, "org_role": "member", "expires_in_hours": 24}
	for k, v := range extra {
		b[k] = v
	}
	return p.ok("POST", "/orgs/{org}/invitations", b)["token"].(string)
}

func (h *harness) join(admin *person, name string, extra obj) *person {
	h.t.Helper()
	p := h.person(name)
	p.ok("POST", "/auth/register", obj{"token": admin.invite(p.name, extra), "user": p.registration()})
	p.loadMe()
	return p
}

func TestBootstrap(t *testing.T) {
	h := newHarness(t)
	ana := h.person("ana")
	if ana.ok("GET", "/status", nil)["initialized"] != false {
		t.Fatal("debería estar vacío")
	}
	token, err := h.s.NewBootstrapToken(t.Context())
	must(t, err)
	ana.fails(403, "bad_bootstrap", "POST", "/auth/bootstrap", obj{"token": "otro", "org_name": "X", "user": ana.registration()})
	tampered := ana.registration()
	tampered["enc_public_key"] = rnd(32) // la firma ya no corresponde
	ana.fails(400, "invalid", "POST", "/auth/bootstrap", obj{"token": token, "org_name": "X", "user": tampered})
	ana.ok("POST", "/auth/bootstrap", obj{"token": token, "org_name": "Acme", "user": ana.registration()})
	eve := h.person("eve")
	eve.fails(403, "bad_bootstrap", "POST", "/auth/bootstrap", obj{"token": token, "org_name": "X", "user": eve.registration()})
	if _, err := h.s.NewBootstrapToken(t.Context()); !errors.Is(err, ErrInitialized) {
		t.Fatalf("se generó otro token con usuarios: %v", err)
	}
	eve.fails(404, "bad_invitation", "POST", "/auth/register", obj{"token": "nada", "user": eve.registration()})
}

func TestSessionsAndCSRF(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	body := obj{"display_name": "Ana"}
	ana.fails(403, "csrf", "PATCH", "/me", body, func(r *http.Request) { r.Header.Del(csrfHeader) })
	ana.fails(403, "csrf", "PATCH", "/me", body, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") })
	ana.fails(403, "csrf", "PATCH", "/me", body, func(r *http.Request) {
		r.Header.Del("Sec-Fetch-Site")
		r.Header.Set("Origin", "https://evil.test")
	})
	ana.fails(400, "invalid", "PATCH", "/me", obj{"is_instance_admin": true})
	ana.fails(400, "invalid", "PATCH", "/me", obj{"auto_lock_minutes": 600})
	// La cookie no sirve como Bearer, ni al revés.
	stolen := *ana
	stolen.bearer = sessionPrefix + ana.cookie
	stolen.fails(401, "unauthorized", "GET", "/me", nil)

	old := ana.cookie
	ana.ok("POST", "/auth/login", obj{"username": strings.ToUpper(ana.name), "auth_secret": ana.secret})
	if ana.cookie == old {
		t.Fatal("el identificador de sesión no se regeneró")
	}
	gone := *ana
	gone.cookie = old
	gone.fails(401, "unauthorized", "GET", "/me", nil)

	cli := *ana
	cli.cookie = ""
	fromCLI := func(api string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("X-Zek-Client", "cli"); r.Header.Set(apiHeader, api) }
	}
	credentials := obj{"username": ana.name, "auth_secret": ana.secret}
	cli.fails(400, "client_outdated", "POST", "/auth/login", credentials, fromCLI("")) // la 1.0.0
	_, out := cli.call("POST", "/auth/login", credentials, fromCLI(strconv.Itoa(apiVersion)))
	cli.bearer = out["token"].(string)
	cli.loadMe()
	if n := len(ana.ok("GET", "/me/sessions", nil)["list"].([]any)); n != 2 {
		t.Fatalf("sesiones: %d", n)
	}
	ana.ok("POST", "/me/sessions/revoke-others", nil)
	cli.fails(401, "unauthorized", "GET", "/me", nil)
	ana.ok("POST", "/auth/logout", nil)
	ana.fails(401, "unauthorized", "GET", "/me", nil)
}

func TestLoginDoesNotRevealUsersAndBacksOff(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	x := h.person("x")
	real := x.ok("POST", "/auth/prelogin", obj{"username": ana.name})
	a := x.ok("POST", "/auth/prelogin", obj{"username": "nadie"})
	b := x.ok("POST", "/auth/prelogin", obj{"username": "nadie"})
	if a["client_salt"] != b["client_salt"] || len(a["client_salt"].(string)) != len(real["client_salt"].(string)) || fmt.Sprint(a["kdf"]) != fmt.Sprint(real["kdf"]) {
		t.Fatal("la sal señuelo se distingue de una real")
	}
	r1, r2 := x.ok("POST", "/auth/recover/begin", obj{"username": ana.name}), x.ok("POST", "/auth/recover/begin", obj{"username": "nadie"})
	if len(r1["recovery_keys"].(string)) != len(r2["recovery_keys"].(string)) {
		t.Fatal("la recuperación revela si existe la cuenta")
	}
	for range 5 {
		x.fails(401, "bad_credentials", "POST", "/auth/login", obj{"username": ana.name, "auth_secret": rnd(32)})
	}
	x.fails(429, "rate_limited", "POST", "/auth/login", obj{"username": ana.name, "auth_secret": ana.secret})
	// El bloqueo es por usuario e IP: nadie puede dejar fuera a Ana desde otra.
	ana.ok("POST", "/auth/login", obj{"username": ana.name, "auth_secret": ana.secret})
}

func TestTOTP(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	ana.fails(403, "bad_password", "POST", "/me/totp", obj{"auth_secret": rnd(32)}) // una sesión robada no basta
	secret := ana.ok("POST", "/me/totp", obj{"auth_secret": ana.secret})["secret"].(string)
	var stored []byte
	must(t, h.admin.QueryRow(t.Context(), "SELECT totp_secret FROM users WHERE id=$1", ana.id).Scan(&stored))
	if bytes.Contains(stored, []byte(secret)) {
		t.Fatal("secreto TOTP en claro en la base de datos")
	}
	code, err := totp.GenerateCode(secret, time.Now())
	must(t, err)
	codes := ana.ok("POST", "/me/totp/enable", obj{"code": code})["backup_codes"].([]any)
	if len(codes) != 10 {
		t.Fatal("faltan códigos de respaldo")
	}
	login := func() string {
		return ana.ok("POST", "/auth/login", obj{"username": ana.name, "auth_secret": ana.secret})["ticket"].(string)
	}
	ana.fails(401, "bad_code", "POST", "/auth/mfa/totp", obj{"ticket": login(), "code": code}) // repetición
	ticket := login()
	backup := strings.ToLower(codes[0].(string))
	ana.ok("POST", "/auth/mfa/totp", obj{"ticket": ticket, "code": backup})
	ana.fails(401, "mfa_expired", "POST", "/auth/mfa/totp", obj{"ticket": ticket, "code": codes[1]})
	ana.fails(401, "bad_code", "POST", "/auth/mfa/totp", obj{"ticket": login(), "code": backup}) // un solo uso
	ana.fails(403, "bad_password", "POST", "/me/totp/disable", obj{"auth_secret": rnd(32)})
	ana.ok("POST", "/me/totp/disable", obj{"auth_secret": ana.secret})
}

func TestRecovery(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	x := h.person("x")
	finish := func(sign *person) (obj, []byte) {
		b := x.ok("POST", "/auth/recover/begin", obj{"username": ana.name})
		var challenge []byte
		must(t, json.Unmarshal([]byte(`"`+b["challenge"].(string)+`"`), &challenge))
		salt, secret, wrapped, rec := rnd(32), rnd(32), rnd(92), rnd(92)
		sum := sha256.Sum256(bytes.Join([][]byte{salt, secret, wrapped, rec}, nil))
		return obj{"id": b["id"], "client_salt": salt, "kdf": obj{"memory_kib": 65536, "iterations": 3, "parallelism": 1}, "auth_secret": secret, "wrapped_keys": wrapped, "recovery_keys": rec,
			"signature": sign.sig([]byte("zek-v1-recover\x00"), challenge, sum[:])}, secret
	}
	bad, _ := finish(x)
	x.fails(403, "bad_recovery", "POST", "/auth/recover/finish", bad)
	good, secret := finish(ana)
	x.ok("POST", "/auth/recover/finish", good)
	x.fails(403, "bad_recovery", "POST", "/auth/recover/finish", good) // desafío de un solo uso
	ana.fails(401, "unauthorized", "GET", "/me", nil)                  // cierra todas las sesiones
	ana.fails(401, "bad_credentials", "POST", "/auth/login", obj{"username": ana.name, "auth_secret": ana.secret})
	ana.ok("POST", "/auth/login", obj{"username": ana.name, "auth_secret": secret})
}

func TestSecretsAndRoles(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev", "prod")
	dev, prod := envs[0], envs[1]
	path := func(env uuid.UUID) string {
		return fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s/secrets", project, env)
	}

	bob := h.join(ana, "bob", obj{"project_id": project, "project_role": "developer", "env_access": []obj{{"environment_id": dev, "can_write": true}}})
	bob.fails(403, "key_pending", "GET", path(dev), nil)
	bob.fails(404, "not_found", "GET", path(prod), nil)
	if n := len(bob.ok("GET", "/orgs/{org}/projects/"+project.String(), nil)["environments"].([]any)); n != 1 {
		t.Fatalf("bob ve %d entornos", n)
	}
	wraps := fmt.Sprintf("/orgs/{org}/projects/%s/wraps", project)
	w := ana.wrap(project, dev, 1, bob)
	w["key_version"] = 1
	forged := obj{}
	for k, v := range w {
		forged[k] = v
	}
	forged["ciphertext"] = rnd(60)
	ana.fails(400, "invalid", "POST", wraps, obj{"wraps": []obj{forged}})
	noPerm := ana.wrap(project, prod, 1, bob)
	noPerm["key_version"] = 1
	ana.fails(409, "stale", "POST", wraps, obj{"wraps": []obj{noPerm}})
	bob.fails(403, "forbidden", "POST", wraps, obj{"wraps": []obj{w}})
	ana.ok("POST", wraps, obj{"wraps": []obj{w}})

	id := v7()
	bob.ok("POST", path(dev), obj{"key_version": 1, "create": []obj{{"id": id, "ciphertext": rnd(100)}}})
	bob.fails(400, "invalid", "POST", path(dev), obj{"key_version": 1, "create": []obj{{"id": uuid.New(), "ciphertext": rnd(100)}}})
	bob.ok("POST", path(dev), obj{"key_version": 1, "update": []obj{{"id": id, "version": 2, "ciphertext": rnd(100)}}})
	// Dos ediciones a la vez: la segunda se rechaza y no pisa la primera.
	ana.fails(409, "stale", "POST", path(dev), obj{"key_version": 1, "update": []obj{{"id": id, "version": 2, "ciphertext": rnd(100)}}})
	// Un lote con un fallo no deja nada a medias.
	ana.fails(409, "stale", "POST", path(dev), obj{"key_version": 1, "create": []obj{{"id": v7(), "ciphertext": rnd(99)}}, "delete": []uuid.UUID{v7()}})
	if n := len(ana.ok("GET", path(dev), nil)["secrets"].([]any)); n != 1 {
		t.Fatalf("quedaron %d secretos", n)
	}
	if n := len(ana.ok("GET", path(dev)+"/"+id.String()+"/versions", nil)["list"].([]any)); n != 2 {
		t.Fatalf("versiones: %d", n)
	}
	ana.fails(428, "confirm_required", "POST", path(prod), obj{"key_version": 1, "create": []obj{{"id": v7(), "ciphertext": rnd(50)}}})
	ana.ok("POST", path(prod), obj{"key_version": 1, "confirm": "prod", "create": []obj{{"id": v7(), "ciphertext": rnd(50)}}})
	// Un secreto no puede tocarse a través de otro entorno.
	ana.fails(409, "stale", "POST", path(prod), obj{"key_version": 1, "confirm": "prod", "delete": []uuid.UUID{id}})

	member := fmt.Sprintf("/orgs/{org}/projects/%s/members/%s", project, bob.id)
	ana.ok("PATCH", member, obj{"role": "viewer", "env_access": []obj{{"environment_id": dev, "can_write": true}}})
	bob.ok("GET", path(dev), nil)
	bob.fails(403, "forbidden", "POST", path(dev), obj{"key_version": 1, "delete": []uuid.UUID{id}})
	bob.fails(403, "forbidden", "GET", "/orgs/{org}/audit?project_id="+project.String(), nil)
	bob.fails(403, "forbidden", "POST", "/orgs/{org}/invitations", obj{"username": "z-z-z", "org_role": "admin", "expires_in_hours": 1})
	ana.fails(409, "last_admin", "PATCH", fmt.Sprintf("/orgs/{org}/projects/%s/members/%s", project, ana.id), obj{"role": "viewer"})
}

func (p *person) personal(project, env uuid.UUID, version int32) obj {
	eph, ct := rnd(32), rnd(60)
	return obj{"version": version, "ephemeral_key": eph, "ciphertext": ct, "signature": p.sig(personalAAD(uuid.MustParse(p.org), project, env, p.id, version), eph, ct)}
}

func (p *person) approveKey(project, env uuid.UUID, version int32, to *person) {
	p.h.t.Helper()
	w := p.wrap(project, env, version, to)
	w["key_version"] = version
	p.ok("POST", fmt.Sprintf("/orgs/{org}/projects/%s/wraps", project), obj{"wraps": []obj{w}})
}

func TestTrash(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev")
	bob := h.join(ana, "bob", obj{"project_id": project, "project_role": "developer", "env_access": []obj{{"environment_id": envs[0], "can_write": true}}})
	ana.approveKey(project, envs[0], 1, bob)
	base := fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s", project, envs[0])
	secrets, a, b := base+"/secrets", v7(), v7()
	count := func(path string) int {
		out := ana.ok("GET", base+path, nil)
		if l, ok := out["secrets"].([]any); ok {
			return len(l)
		}
		return len(out["list"].([]any))
	}
	ana.ok("POST", secrets, obj{"key_version": 1, "create": []obj{{"id": a, "ciphertext": rnd(80)}, {"id": b, "ciphertext": rnd(80)}}})
	bob.ok("POST", secrets, obj{"key_version": 1, "delete": []uuid.UUID{a, b}})
	if count("/secrets") != 0 || count("/trash") != 2 {
		t.Fatal("lo borrado debe ir a la papelera")
	}
	ana.fails(409, "stale", "POST", secrets, obj{"key_version": 1, "update": []obj{{"id": a, "version": 2, "ciphertext": rnd(80)}}})
	ana.fails(409, "stale", "POST", secrets, obj{"key_version": 1, "delete": []uuid.UUID{a}})
	ana.fails(404, "not_found", "GET", secrets+"/"+a.String()+"/versions", nil)
	// Rotar sin volver a cifrar la papelera la dejaría ilegible.
	rot := obj{"environment_id": envs[0], "key_version": 2, "wraps": []obj{ana.wrap(project, envs[0], 2, ana), ana.wrap(project, envs[0], 2, bob)}, "secrets": []obj{}}
	ana.fails(409, "stale", "POST", base+"/rotation", rot)
	bob.ok("POST", secrets, obj{"key_version": 1, "restore": []uuid.UUID{a}})
	ana.fails(409, "stale", "POST", secrets, obj{"key_version": 1, "restore": []uuid.UUID{a}})
	if count("/secrets") != 1 || count("/trash") != 1 {
		t.Fatal("restaurar")
	}
	bob.fails(403, "forbidden", "POST", base+"/trash/purge", obj{"ids": []uuid.UUID{b}})
	ana.fails(409, "stale", "POST", base+"/trash/purge", obj{"ids": []uuid.UUID{a}}) // solo lo que está en la papelera
	ana.ok("POST", base+"/trash/purge", obj{"ids": []uuid.UUID{b}})

	ana.ok("POST", secrets, obj{"key_version": 1, "delete": []uuid.UUID{a}})
	must(t, h.s.PurgeExpiredTrash(t.Context()))
	if count("/trash") != 1 {
		t.Fatal("se borró antes de tiempo")
	}
	_, err := h.admin.Exec(t.Context(), "UPDATE secrets SET deleted_at = now() - interval '31 days' WHERE id=$1", a)
	must(t, err)
	must(t, h.s.PurgeExpiredTrash(t.Context()))
	var left int
	must(t, h.admin.QueryRow(t.Context(), "SELECT count(*) FROM secret_versions").Scan(&left))
	if left != 0 {
		t.Fatalf("quedan %d versiones", left)
	}
	if e := ana.ok("GET", "/orgs/{org}/audit?limit=100", nil)["events"].([]any); !strings.Contains(fmt.Sprint(e), "SECRET_PURGED") || !strings.Contains(fmt.Sprint(e), "expired") {
		t.Fatal("falta la limpieza en la auditoría")
	}
}

func TestPersonalValues(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev", "prod")
	bob := h.join(ana, "bob", obj{"project_id": project, "project_role": "viewer", "env_access": []obj{{"environment_id": envs[0], "can_write": false}}})
	path := func(e uuid.UUID) string {
		return fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s/personal", project, e)
	}
	bob.fails(403, "key_pending", "GET", path(envs[0]), nil)
	ana.approveKey(project, envs[0], 1, bob)
	if bob.ok("GET", path(envs[0]), nil)["version"] != 0.0 {
		t.Fatal("aún no tiene")
	}
	bob.ok("PUT", path(envs[0]), bob.personal(project, envs[0], 1)) // basta con poder leer
	bob.fails(409, "stale", "PUT", path(envs[0]), bob.personal(project, envs[0], 1))
	bob.fails(409, "stale", "PUT", path(envs[0]), bob.personal(project, envs[0], 3))
	bob.ok("PUT", path(envs[0]), bob.personal(project, envs[0], 2))
	bob.fails(404, "not_found", "PUT", path(envs[1]), bob.personal(project, envs[1], 1))
	bob.fails(400, "invalid", "PUT", path(envs[0]), bob.personal(project, envs[1], 3)) // firmado para otro entorno
	if ana.ok("GET", path(envs[0]), nil)["version"] != 0.0 {
		t.Fatal("ana ve los valores de bob")
	}
}

func TestChangeRequests(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("prod")
	prod := envs[0]
	grant := func(write bool) obj {
		return obj{"project_id": project, "project_role": "developer", "env_access": []obj{{"environment_id": prod, "can_write": write}}}
	}
	base := fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s", project, prod)
	setting := obj{"name": "prod", "slug": "prod", "protected": true, "require_approval": true, "confirm": "prod"}
	ana.fails(409, "needs_two", "PATCH", base, setting)
	bob, cat := h.join(ana, "bob", grant(true)), h.join(ana, "cat", grant(false))
	ana.approveKey(project, prod, 1, cat)
	ana.fails(409, "needs_two", "PATCH", base, setting) // cat solo lee
	ana.approveKey(project, prod, 1, bob)
	ana.ok("PATCH", base, setting)

	id := v7()
	create := obj{"key_version": 1, "create": []obj{{"id": id, "ciphertext": rnd(80)}}}
	confirmed := obj{"key_version": 1, "confirm": "prod", "create": create["create"]}
	ana.fails(409, "approval_required", "POST", base+"/secrets", confirmed) // ni quien administra
	propose := func(p *person, batch obj) string {
		c := v7()
		p.ok("POST", base+"/changes", obj{"id": c, "note": rnd(60), "batch": batch})
		return base + "/changes/" + c.String()
	}
	ok := obj{"confirm": "prod"}
	cat.fails(403, "forbidden", "POST", base+"/changes", obj{"id": v7(), "batch": create})
	one := propose(bob, create)
	if p := ana.ok("GET", "/orgs/{org}/projects", nil)["list"].([]any)[0].(obj); p["changes"] != 1.0 {
		t.Fatalf("%v", p)
	}
	if p := bob.ok("GET", "/orgs/{org}/projects", nil)["list"].([]any)[0].(obj); p["changes"] != 0.0 {
		t.Fatal("la propia no espera por ti")
	}
	bob.fails(409, "self", "POST", one+"/approve", ok)
	cat.fails(403, "forbidden", "POST", one+"/approve", ok)
	cat.fails(403, "forbidden", "POST", one+"/close", obj{})
	ana.fails(428, "confirm_required", "POST", one+"/approve", obj{"confirm": ""})
	ana.ok("POST", one+"/approve", ok)
	ana.fails(404, "not_found", "POST", one+"/approve", ok)
	s := ana.ok("GET", base+"/secrets", nil)["secrets"].([]any)
	if len(s) != 1 || s[0].(obj)["author"] != bob.name {
		t.Fatalf("la autoría es de quien propone: %v", s)
	}
	// Dos propuestas sobre la misma versión: la segunda ya no vale.
	edit := func() obj {
		return obj{"key_version": 1, "update": []obj{{"id": id, "version": 2, "ciphertext": rnd(80)}}}
	}
	first, second := propose(bob, edit()), propose(ana, edit())
	bob.ok("POST", second+"/approve", ok)
	ana.fails(409, "stale", "POST", first+"/approve", ok)
	bob.ok("POST", first+"/close", obj{})
	ana.ok("POST", propose(bob, obj{"key_version": 1, "delete": []uuid.UUID{id}})+"/close", obj{})
	// Rotar descarta lo cifrado con la clave anterior.
	propose(bob, edit())
	ana.ok("POST", base+"/rotation", obj{"environment_id": prod, "key_version": 2, "wraps": []obj{ana.wrap(project, prod, 2, ana), ana.wrap(project, prod, 2, bob), ana.wrap(project, prod, 2, cat)},
		"secrets": []obj{{"id": id, "version": 1, "ciphertext": rnd(80)}, {"id": id, "version": 2, "ciphertext": rnd(80)}}})
	if n := len(ana.ok("GET", base+"/changes", nil)["list"].([]any)); n != 0 {
		t.Fatalf("quedan %d propuestas", n)
	}
	// Un token con escritura tampoco se salta la revisión.
	secret := auth.RandomToken()
	hash := sha256.Sum256([]byte(secret))
	public := strings.ReplaceAll(uuid.NewString(), "-", "")
	tok := ana.token(project, prod, "CI", public, hash[:])
	tok["can_write"], tok["key_version"] = true, 2
	ana.ok("POST", fmt.Sprintf("/orgs/{org}/projects/%s/tokens", project), tok)
	ci := h.person("ci")
	ci.bearer = tokenPrefix + public + "." + secret
	ci.fails(409, "approval_required", "POST", "/token/secrets", obj{"key_version": 2, "confirm": "prod", "delete": []uuid.UUID{id}})
	setting["require_approval"] = false
	ana.ok("PATCH", base, setting)
	ana.ok("POST", base+"/secrets", obj{"key_version": 2, "confirm": "prod", "delete": []uuid.UUID{id}})
}

func TestRevokeRotates(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev")
	dev := envs[0]
	base := fmt.Sprintf("/orgs/{org}/projects/%s", project)
	secrets := fmt.Sprintf("%s/environments/%s/secrets", base, dev)
	grant := obj{"project_id": project, "project_role": "developer", "env_access": []obj{{"environment_id": dev, "can_write": true}}}
	bob, eve := h.join(ana, "bob", grant), h.join(ana, "eve", grant)
	for _, p := range []*person{bob, eve} {
		w := ana.wrap(project, dev, 1, p)
		w["key_version"] = 1
		ana.ok("POST", base+"/wraps", obj{"wraps": []obj{w}})
	}
	id := v7()
	ana.ok("POST", secrets, obj{"key_version": 1, "create": []obj{{"id": id, "ciphertext": rnd(80)}}})
	ana.ok("POST", secrets, obj{"key_version": 1, "update": []obj{{"id": id, "version": 2, "ciphertext": rnd(80)}}})
	tokenSecret := auth.RandomToken()
	hash := sha256.Sum256([]byte(tokenSecret))
	public := strings.ReplaceAll(uuid.NewString(), "-", "")
	newToken := ana.token(project, dev, "CI", public, hash[:])
	kept := ana.ok("POST", base+"/tokens", newToken)["id"].(string)
	badKey := ana.token(project, dev, "CI", strings.ReplaceAll(uuid.NewString(), "-", ""), hash[:])
	badKey["enc_public_key"] = rnd(32)
	ana.fails(400, "invalid", "POST", base+"/tokens", badKey) // nadie responde de esa clave
	ci := h.person("ci")
	ci.bearer = tokenPrefix + public + "." + tokenSecret
	ci.ok("GET", "/token/environment", nil)
	ci.fails(403, "forbidden", "POST", "/token/secrets", obj{"key_version": 1, "delete": []uuid.UUID{id}})
	ci.fails(401, "unauthorized", "GET", "/me", nil)
	leaky := *ci
	leaky.bearer += ".wrapkey"
	leaky.fails(401, "unauthorized", "GET", "/token/environment", nil)

	rotation := func(people ...*person) obj {
		wraps := []obj{}
		for _, p := range people {
			wraps = append(wraps, ana.wrap(project, dev, 2, p))
		}
		return obj{"environment_id": dev, "key_version": 2, "wraps": wraps, "secrets": []obj{{"id": id, "version": 1, "ciphertext": rnd(80)}, {"id": id, "version": 2, "ciphertext": rnd(80)}}}
	}
	// Eve tiene su propio token: caerá con ella.
	ana.ok("PATCH", base+"/members/"+eve.id.String(), obj{"role": "admin"})
	evePublic := strings.ReplaceAll(uuid.NewString(), "-", "")
	eve.ok("POST", base+"/tokens", eve.token(project, dev, "de eve", evePublic, hash[:]))
	hers := h.person("hers")
	hers.bearer = tokenPrefix + evePublic + "." + tokenSecret
	hers.ok("GET", "/token/environment", nil)
	if m := ana.ok("GET", fmt.Sprintf("%s/environments/%s/rotation", base, dev), nil); len(m["tokens"].([]any)) != 2 {
		t.Fatalf("%v", m["tokens"])
	}
	revoke := base + "/members/" + eve.id.String() + "/revoke"
	ana.fails(409, "stale", "POST", revoke, obj{"rotations": []obj{rotation(ana, bob, eve)}}) // no puede incluir a la revocada
	ana.fails(409, "stale", "POST", revoke, obj{"rotations": []obj{rotation(ana)}})           // ni olvidar a quien sigue
	partial := rotation(ana, bob)
	partial["secrets"] = partial["secrets"].([]obj)[:1]
	ana.fails(409, "stale", "POST", revoke, obj{"rotations": []obj{partial}})            // ni dejar una versión sin re-cifrar
	eve.ok("GET", secrets, nil)                                                          // nada de lo anterior se aplicó
	ana.fails(409, "stale", "POST", revoke, obj{"rotations": []obj{rotation(ana, bob)}}) // ni dejar un token atrás sin decirlo
	full := rotation(ana, bob)
	full["tokens"] = []obj{{"id": kept, "ephemeral_key": rnd(32), "ciphertext": rnd(60)}}
	ana.ok("POST", revoke, obj{"rotations": []obj{full}})
	eve.fails(404, "not_found", "GET", secrets, nil)
	bob.ok("GET", secrets, nil)
	hers.fails(401, "unauthorized", "GET", "/token/environment", nil)
	if e := ci.ok("GET", "/token/environment", nil); e["wrap_key_version"] != 1.0 || e["key_version"] != 2.0 || len(e["key_links"].([]any)) != 1 {
		t.Fatalf("el token no sobrevive: %v", e)
	}
	bob.fails(409, "stale", "POST", secrets, obj{"key_version": 1, "create": []obj{{"id": v7(), "ciphertext": rnd(80)}}})
	var old int
	must(t, h.admin.QueryRow(t.Context(), "SELECT count(*) FROM secret_versions WHERE key_version<>2").Scan(&old))
	if old != 0 {
		t.Fatalf("quedan %d versiones con la clave antigua", old)
	}

	// Expulsar de la organización corta el acceso y deja el entorno marcado.
	ana.ok("DELETE", "/orgs/{org}/members/"+bob.id.String(), nil)
	bob.fails(404, "not_found", "GET", secrets, nil)
	env := ana.ok("GET", base, nil)["environments"].([]any)[0].(obj)
	if env["rotation_required"] != true {
		t.Fatal("falta marcar la rotación")
	}
}

// Preguntar por un entorno que no ha cambiado no cuenta como leerlo.
func TestTokenNotModified(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev")
	base := fmt.Sprintf("/orgs/{org}/projects/%s", project)
	secret, public := auth.RandomToken(), strings.ReplaceAll(uuid.NewString(), "-", "")
	hash := sha256.Sum256([]byte(secret))
	ana.ok("POST", base+"/tokens", ana.token(project, envs[0], "clúster", public, hash[:]))
	etag := ""
	ask := func(want, reads int) {
		t.Helper()
		r, _ := http.NewRequest(http.MethodGet, h.srv.URL+"/api/v1/token/environment", nil)
		r.Header.Set("Authorization", "Bearer "+tokenPrefix+public+"."+secret)
		r.Header.Set("X-Forwarded-For", ana.ip)
		r.Header.Set("If-None-Match", etag)
		res, err := http.DefaultClient.Do(r)
		must(t, err)
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var n int
		must(t, h.admin.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE action='SECRET_READ'").Scan(&n))
		if res.StatusCode != want || n != reads || (want == 304) != (len(body) == 0) {
			t.Fatalf("estado %d, %d lecturas, %d bytes", res.StatusCode, n, len(body))
		}
		if want == 200 {
			etag = res.Header.Get("ETag")
		}
	}
	ask(200, 1)
	ask(304, 1)
	etag = "W/" + etag
	ask(304, 1)
	ana.ok("POST", fmt.Sprintf("%s/environments/%s/secrets", base, envs[0]), obj{"key_version": 1, "create": []obj{{"id": v7(), "ciphertext": rnd(80)}}})
	ask(200, 2)
	ask(304, 2)
}

func TestTenantIsolation(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev")
	ana.ok("PUT", fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s/personal", project, envs[0]), ana.personal(project, envs[0], 1))
	mal := h.join(ana, "mal", nil)
	other := ana.ok("POST", "/orgs", obj{"name": "Otra"})["id"].(string)
	mal.fails(404, "not_found", "GET", "/orgs/"+other+"/projects", nil)
	mal.fails(404, "not_found", "GET", "/orgs/{org}/projects/"+project.String(), nil) // no es miembro
	if n := len(mal.ok("GET", "/orgs/{org}/projects", nil)["list"].([]any)); n != 0 {
		t.Fatal("mal ve proyectos ajenos")
	}
	// Un proyecto real pedido a través de otra organización no existe.
	ana.fails(404, "not_found", "GET", fmt.Sprintf("/orgs/%s/projects/%s/environments/%s/secrets", other, project, envs[0]), nil)

	// Y aunque el código fallara, la base de datos no cruza organizaciones.
	app, err := pgx.Connect(t.Context(), h.appDB)
	must(t, err)
	defer func() { _ = app.Close(context.Background()) }()
	count := func(org, table string) (n int) {
		tx, err := app.Begin(t.Context())
		must(t, err)
		defer func() { _ = tx.Rollback(context.Background()) }()
		_, err = tx.Exec(t.Context(), "SELECT set_config('app.current_org_id',$1,true)", org)
		must(t, err)
		must(t, tx.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n))
		return n
	}
	for _, table := range []string{"projects", "environments", "environment_key_wraps", "project_members", "audit_logs", "personal_values"} {
		if count(ana.org, table) == 0 {
			t.Fatalf("%s: la prueba no tiene datos", table)
		}
		if n := count("", table); n != 0 {
			t.Fatalf("%s: %d filas visibles sin contexto", table, n)
		}
		if n := count(other, table); n != 0 && table != "audit_logs" {
			t.Fatalf("%s: %d filas visibles desde otra organización", table, n)
		}
	}
	for _, q := range []string{"UPDATE audit_logs SET action='X'", "DELETE FROM audit_logs", "TRUNCATE secrets", "DROP TABLE secrets", "ALTER TABLE secrets DISABLE ROW LEVEL SECURITY"} {
		if _, err := app.Exec(t.Context(), q); err == nil {
			t.Fatalf("zek_app pudo ejecutar %q", q)
		}
	}
}

// Toda tabla con org_id debe tener RLS: protege frente a futuras migraciones.
func TestEveryTenantTableHasRLS(t *testing.T) {
	h := newHarness(t)
	rows, err := h.admin.Query(t.Context(), `SELECT c.relname FROM pg_class c JOIN pg_attribute a ON a.attrelid=c.oid AND a.attname='org_id'
		WHERE c.relkind='r' AND c.relnamespace='public'::regnamespace AND NOT c.relrowsecurity`)
	must(t, err)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	if len(names) > 0 {
		t.Fatalf("tablas sin RLS: %v", names)
	}
}

func TestOrgPolicies(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	policy := obj{"name": "Acme", "require_mfa": false, "session_max_minutes": 1440, "ip_allowlist": []string{"192.0.2.0/24"}}
	ana.fails(409, "self_lockout", "PATCH", "/orgs/{org}", policy)
	policy["ip_allowlist"] = []string{ana.ip}
	ana.ok("PATCH", "/orgs/{org}", policy)
	home := *ana
	home.ip = "198.51.100.7"
	home.fails(403, "ip_blocked", "GET", "/orgs/{org}/projects", nil)
	// Una IP inventada por el cliente no cuenta: solo la que añade el proxy.
	home.fails(403, "ip_blocked", "GET", "/orgs/{org}/projects", nil, func(r *http.Request) { r.Header.Set("X-Forwarded-For", ana.ip+", 198.51.100.7") })
	policy["require_mfa"] = true
	ana.fails(409, "self_lockout", "PATCH", "/orgs/{org}", policy)
	_, err := h.admin.Exec(t.Context(), "UPDATE organizations SET require_mfa=true")
	must(t, err)
	ana.fails(403, "mfa_required", "GET", "/orgs/{org}/projects", nil)
	ana.fails(400, "invalid", "POST", "/orgs/{org}/delete", obj{"confirm": "Acme"}, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
		r.URL.Path = "/api/v1/auth/bootstrap"
	})
}

// Quien pierde el acceso no puede volver con lo que creó o recibió antes.
func TestRemovalLeavesNoWayBack(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev", "prod")
	base := fmt.Sprintf("/orgs/{org}/projects/%s", project)
	eve := h.person("eve")
	spare := ana.invite(eve.name, nil) // segundo enlace, sin usar
	eve.ok("POST", "/auth/register", obj{"token": ana.invite(eve.name, obj{"project_id": project, "project_role": "admin"}), "user": eve.registration()})
	eve.loadMe()
	w := ana.wrap(project, envs[0], 1, eve)
	w["key_version"] = 1
	ana.ok("POST", base+"/wraps", obj{"wraps": []obj{w}})

	secret := auth.RandomToken()
	hash := sha256.Sum256([]byte(secret))
	public := strings.ReplaceAll(uuid.NewString(), "-", "")
	eve.ok("POST", base+"/tokens", eve.token(project, envs[0], "de eve", public, hash[:]))
	accomplice := h.person("accomplice")
	link := eve.invite(accomplice.name, obj{"project_id": project, "project_role": "developer"})
	ci := h.person("ci")
	ci.bearer = tokenPrefix + public + "." + secret
	ci.ok("GET", "/token/environment", nil)

	ana.ok("DELETE", "/orgs/{org}/members/"+eve.id.String(), nil)
	ci.fails(401, "unauthorized", "GET", "/token/environment", nil)
	accomplice.fails(404, "bad_invitation", "POST", "/auth/invitations/lookup", obj{"token": link})
	eve.fails(404, "bad_invitation", "POST", "/me/invitations/accept", obj{"token": spare})
}

// Nadie ve más de lo que le toca, ni siquiera en los recuentos.
func TestLeastPrivilegeListings(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev", "prod")
	bob := h.join(ana, "bob", obj{"project_id": project, "project_role": "viewer", "env_access": []obj{{"environment_id": envs[0], "can_write": false}}})
	if p := bob.ok("GET", "/orgs/{org}/projects", nil)["list"].([]any)[0].(obj); p["environments"] != 1.0 || p["pending_keys"] != nil {
		t.Fatalf("%v", p)
	}
	bob.fails(403, "forbidden", "GET", "/orgs/{org}/members", nil)
	ana.ok("GET", "/orgs/{org}/members", nil)
	ana.fails(400, "invalid", "PATCH", "/me", obj{"display_name": "nulo\x00"})
	ana.ok("PATCH", "/me", obj{"display_name": strings.Repeat("ñ", 128)})
}

func TestInvitationSingleUse(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	bob := h.person("bob")
	token := ana.invite(bob.name, nil)
	eve := h.person("eve")
	eve.fails(400, "invalid", "POST", "/auth/register", obj{"token": token, "user": eve.registration()})
	if v := bob.ok("POST", "/auth/invitations/lookup", obj{"token": token}); v["org_name"] != "Acme" || v["account_exists"] != false || v["inviter"].(map[string]any)["username"] != ana.name {
		t.Fatalf("%v", v)
	}
	bob.ok("POST", "/auth/register", obj{"token": token, "user": bob.registration()})
	bob.fails(404, "bad_invitation", "POST", "/auth/invitations/lookup", obj{"token": token})
	ana.fails(409, "already_member", "POST", "/orgs/{org}/invitations", obj{"username": bob.name, "org_role": "member", "expires_in_hours": 1})
	var raw int
	must(t, h.admin.QueryRow(t.Context(), "SELECT count(*) FROM invitations WHERE token_hash=$1", token).Scan(&raw))
	if raw != 0 {
		t.Fatal("token de invitación guardado en claro")
	}
	late := h.person("late")
	expired := ana.invite(late.name, nil)
	_, err := h.admin.Exec(t.Context(), "UPDATE invitations SET expires_at=now()-interval '1 second' WHERE username=$1", late.name)
	must(t, err)
	late.fails(404, "bad_invitation", "POST", "/auth/register", obj{"token": expired, "user": late.registration()})
}

func TestPins(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	bob := h.join(ana, "bob", nil)
	pin := func(keys []byte) obj {
		return obj{"pins": []obj{{"subject_id": bob.id, "public_keys": keys, "verified": true, "signature": ana.sig([]byte("zek-v1-pin\x00"), ana.id[:], bob.id[:], keys, []byte{1})}}}
	}
	keys := append(append([]byte{}, bob.enc...), bob.signPub()...)
	ana.ok("PUT", "/me/pins", pin(keys))
	ana.ok("PUT", "/me/pins", pin(keys))
	ana.fails(409, "key_changed", "PUT", "/me/pins", pin(rnd(64)))
	bob.fails(400, "invalid", "PUT", "/me/pins", pin(keys))
}

func TestAuditChain(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	ana.project("dev")
	org := uuid.MustParse(ana.org)
	ctx := t.Context()
	verify := func() string {
		var problem string
		must(t, pgx.BeginFunc(ctx, h.admin, func(tx pgx.Tx) error {
			r, err := domain.VerifyChain(ctx, db.New(tx), org)
			if err == nil {
				problem = r.Problem
			}
			return err
		}))
		return problem
	}
	if p := verify(); p != "" {
		t.Fatal(p)
	}
	for _, tamper := range []string{
		"UPDATE audit_logs SET actor_name='otro' WHERE seq=2",
		"UPDATE audit_logs SET metadata='{\"mfa\": false }' WHERE seq=2",
		"DELETE FROM audit_logs WHERE seq=2",
		"DELETE FROM audit_logs WHERE seq=(SELECT max(seq) FROM audit_logs)",
		"DELETE FROM audit_logs; DELETE FROM audit_heads",
	} {
		tx, err := h.admin.Begin(ctx)
		must(t, err)
		_, err = tx.Exec(ctx, tamper)
		must(t, err)
		r, err := domain.VerifyChain(ctx, db.New(tx), org)
		must(t, err)
		if r.Problem == "" {
			t.Fatalf("no se detectó: %s", tamper)
		}
		must(t, tx.Rollback(ctx))
	}
	orgs, err := db.New(h.admin).ListAuditOrgs(ctx)
	must(t, err)
	if len(orgs) != 1 || orgs[0] != org {
		t.Fatalf("%v", orgs)
	}
	page := ana.ok("GET", "/orgs/{org}/audit?limit=1", nil)
	if len(page["events"].([]any)) != 1 || page["has_more"] != true {
		t.Fatalf("%v", page)
	}
}

func TestQuorum(t *testing.T) {
	h := newHarness(t)
	ana := h.bootstrap()
	project, envs := ana.project("dev")
	bob, cat := h.join(ana, "bob", nil), h.join(ana, "cat", obj{"org_role": "admin"})
	id, pub := v7(), rnd(32)
	org := uuid.MustParse(ana.org)
	share := func(p *person) obj { return obj{"custodian_id": p.id, "ephemeral_key": rnd(32), "ciphertext": rnd(61)} }
	body := obj{"id": id, "public_key": pub, "threshold": 2, "signature": ana.sig([]byte("zek-v1-org-recovery\x00"), org[:], id[:], pub, []byte{0, 0, 0, 2}),
		"shares": []obj{share(ana), share(bob)}, "wraps": []obj{{"recovery_id": id, "project_id": project, "environment_id": envs[0], "key_version": 1, "ephemeral_key": rnd(32), "ciphertext": rnd(60)}}}
	bob.fails(403, "forbidden", "POST", "/orgs/{org}/recovery", body)
	ana.ok("POST", "/orgs/{org}/recovery", body)
	if q := ana.ok("GET", "/orgs/{org}/recovery", nil); len(q["uncovered"].([]any)) != 0 {
		t.Fatalf("%v", q)
	}
	req := "/orgs/{org}/recovery/requests/" + cat.ok("POST", "/orgs/{org}/recovery/requests", obj{"reason": "Ana perdió su clave"})["id"].(string)
	approval := func() obj { return obj{"ephemeral_key": rnd(32), "ciphertext": rnd(61)} }
	bob.ok("POST", req+"/approve", approval())
	bob.fails(409, "already_approved", "POST", req+"/approve", approval())
	cat.fails(404, "not_found", "POST", req+"/approve", approval()) // no es custodia
	cat.fails(409, "no_quorum", "GET", req+"/material", nil)
	w := cat.wrap(project, envs[0], 1, cat)
	w["project_id"], w["key_version"] = project, 1
	cat.fails(403, "forbidden", "POST", req+"/complete", obj{"wraps": []obj{w}})
	ana.ok("POST", req+"/approve", approval())
	ana.fails(403, "forbidden", "GET", req+"/material", nil) // solo quien la pidió
	if m := cat.ok("GET", req+"/material", nil); len(m["wraps"].([]any)) != 1 || len(m["shares"].([]any)) != 2 {
		t.Fatalf("%v", m)
	}
	cat.ok("POST", req+"/complete", obj{"wraps": []obj{w}})
	cat.ok("GET", fmt.Sprintf("/orgs/{org}/projects/%s/environments/%s/secrets", project, envs[0]), nil)
}

func TestSPAHeaders(t *testing.T) {
	h := newHarness(t)
	must(t, os.WriteFile(h.s.cfg.WebDir+"/index.html", []byte(`<meta content="`+noncePlaceholder+`">`), 0o600))
	srv := httptest.NewServer(h.s.Handler())
	defer srv.Close()
	get := func() (string, string) {
		res, err := http.Get(srv.URL + "/invite/abc")
		must(t, err)
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return string(b), res.Header.Get("Content-Security-Policy")
	}
	b1, csp := get()
	b2, _ := get()
	nonce := strings.TrimSuffix(strings.TrimPrefix(b1, `<meta content="`), `">`)
	if b1 == b2 || !strings.Contains(csp, "'nonce-"+nonce+"'") || strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("CSP: %s\n%s", csp, b1)
	}
	must(t, os.Mkdir(h.s.cfg.WebDir+"/assets", 0o700))
	res, err := http.Get(srv.URL + "/assets/")
	must(t, err)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatal("se listan los archivos de /assets/")
	}
}
