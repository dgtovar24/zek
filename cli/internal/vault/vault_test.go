package vault

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/cli/internal/client"
	"github.com/dgtovar24/zek/cli/internal/crypto"
)

// world es un servidor falso con un entorno que Bruno compartió con Ana. Las
// pruebas lo alteran como haría un servidor comprometido.
type world struct {
	master     []byte
	ana, bruno *crypto.Identity
	me         client.Me
	signer     client.Signer
	project    client.Project
	ref        crypto.EnvRef
	key        []byte
	secrets    client.Secrets
	pins       []client.Pin
	batch      *client.Batch
	api        *client.Client
	asked      int
	answer     Trust
}

func setup(t *testing.T) *world {
	t.Helper()
	w := &world{master: crypto.Random(32), ana: crypto.NewIdentity(), bruno: crypto.NewIdentity(), key: crypto.Random(32), answer: Verified}
	w.me = client.Me{ID: uuid.New(), Username: "ana", EncPublicKey: w.ana.Public().Enc, SignPublicKey: w.ana.Public().Sign, WrappedKeys: w.ana.SealIdentity(w.master, "ana")}
	w.signer = client.Signer{ID: uuid.New(), Username: "bruno", EncPublicKey: w.bruno.Public().Enc, SignPublicKey: w.bruno.Public().Sign}
	w.project = client.Project{ID: uuid.New(), Name: "Tienda", Environments: []client.Environment{{ID: uuid.New(), Slug: "dev", CanWrite: true}, {ID: uuid.New(), Slug: "prod"}}}
	w.ref = crypto.EnvRef{Org: uuid.New(), Project: w.project.ID, Env: w.project.Environments[0].ID, KeyVersion: 3}
	w.wrap(t, w.bruno, w.signer)
	w.add(t, "B", "2", 4)
	w.add(t, "A", "1", 1)

	mux := http.NewServeMux()
	reply := func(v func() any) http.HandlerFunc {
		return func(rw http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(rw).Encode(v()) }
	}
	mux.HandleFunc("GET /api/v1/me", reply(func() any { return w.me }))
	mux.HandleFunc("GET /api/v1/me/pins", reply(func() any { return w.pins }))
	mux.HandleFunc("PUT /api/v1/me/pins", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Pins []client.Pin }
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.pins = append(w.pins, in.Pins...)
		rw.WriteHeader(http.StatusNoContent)
	})
	path := "/api/v1/orgs/" + w.ref.Org.String() + "/projects/" + w.ref.Project.String() + "/environments/{env}/secrets"
	mux.HandleFunc("GET "+path, reply(func() any { return w.secrets }))
	mux.HandleFunc("POST "+path, func(rw http.ResponseWriter, r *http.Request) {
		w.batch = new(client.Batch)
		_ = json.NewDecoder(r.Body).Decode(w.batch)
		rw.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	var err error
	if w.api, err = client.New(srv.URL, "", "x", "test"); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) wrap(t *testing.T, by *crypto.Identity, s client.Signer) {
	t.Helper()
	e, sig, err := by.WrapEnvKey(w.key, w.ref, w.me.ID, w.ana.Public().Enc)
	if err != nil {
		t.Fatal(err)
	}
	w.secrets.KeyVersion = w.ref.KeyVersion
	w.secrets.Wrap = client.Wrap{KeyVersion: w.ref.KeyVersion, EphemeralKey: e.EphemeralKey, Ciphertext: e.Ciphertext, Signature: sig, Signer: s}
}

func (w *world) add(t *testing.T, k, v string, version uint32) {
	t.Helper()
	id := uuid.New()
	ct, err := w.ref.SealSecret(w.key, id, version, crypto.Secret{Key: k, Value: v, Tags: []string{"t"}, Comment: "c"})
	if err != nil {
		t.Fatal(err)
	}
	w.secrets.Secrets = append(w.secrets.Secrets, client.Secret{ID: id, Version: version, Ciphertext: ct})
}

func (w *world) open(slug string) (*Env, error) {
	v, err := Unlock(context.Background(), w.api, w.master, "ana")
	if err != nil {
		return nil, err
	}
	v.Ask = func(string, string) (Trust, error) { w.asked++; return w.answer, nil }
	return v.Open(context.Background(), w.ref.Org, &w.project, slug)
}

func TestOpenAndTrust(t *testing.T) {
	w := setup(t)
	for range 2 { // la segunda vez ya no pregunta
		e, err := w.open("dev")
		if err != nil {
			t.Fatal(err)
		}
		if len(e.Secrets) != 2 || e.Secrets[0].Key != "A" || e.Find("B").Value != "2" || e.Find("C") != nil {
			t.Fatalf("%+v", e.Secrets)
		}
	}
	if w.asked != 1 || len(w.pins) != 1 {
		t.Fatalf("preguntó %d veces, %d huellas", w.asked, len(w.pins))
	}

	w = setup(t)
	w.answer = Reject
	if _, err := w.open("dev"); err == nil || len(w.pins) != 0 {
		t.Fatal("sin confirmación no se abre:", err)
	}
	if _, err := w.open("no"); err == nil || !strings.Contains(err.Error(), "[dev prod]") {
		t.Fatal(err)
	}
}

func TestCompromisedServer(t *testing.T) {
	var changed *KeyChangedError
	mallory := crypto.NewIdentity()
	asMallory := func(s client.Signer) client.Signer {
		s.EncPublicKey, s.SignPublicKey = mallory.Public().Enc, mallory.Public().Sign
		return s
	}
	for name, tamper := range map[string]func(t *testing.T, w *world) func(error) bool{
		"cambia la clave de quien comparte": func(t *testing.T, w *world) func(error) bool {
			w.wrap(t, mallory, asMallory(w.signer))
			return func(err error) bool { return errors.As(err, &changed) }
		},
		"se hace pasar por la propia persona": func(t *testing.T, w *world) func(error) bool {
			w.wrap(t, mallory, asMallory(client.Signer{ID: w.me.ID, Username: "ana"}))
			return func(err error) bool { return errors.As(err, &changed) }
		},
		"cambia las claves propias": func(_ *testing.T, w *world) func(error) bool {
			w.me.SignPublicKey = mallory.Public().Sign
			return func(err error) bool { return errors.As(err, &changed) }
		},
		"firma con otra clave": func(t *testing.T, w *world) func(error) bool {
			w.wrap(t, mallory, w.signer)
			return func(err error) bool { return errors.Is(err, crypto.ErrIntegrity) }
		},
		"entrega una clave de otra versión": func(_ *testing.T, w *world) func(error) bool {
			w.secrets.KeyVersion++
			return func(err error) bool { return errors.Is(err, crypto.ErrIntegrity) }
		},
		"falsifica una huella": func(_ *testing.T, w *world) func(error) bool {
			w.pins[0].PublicKeys = append(append([]byte{}, mallory.Public().Enc...), mallory.Public().Sign...)
			return func(err error) bool { return err != nil && strings.Contains(err.Error(), "alteró tu lista") }
		},
		"presenta un valor antiguo como nuevo": func(_ *testing.T, w *world) func(error) bool {
			w.secrets.Secrets[0].Version++
			return func(err error) bool { return err != nil && strings.Contains(err.Error(), "1 de 2 secretos") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := setup(t)
			if _, err := w.open("dev"); err != nil { // fija la huella de Bruno
				t.Fatal(err)
			}
			ok := tamper(t, w)
			if _, err := w.open("dev"); !ok(err) {
				t.Fatalf("no se detecta: %v", err)
			}
			if w.asked != 1 {
				t.Fatal("no debe ofrecer confiar en la clave nueva")
			}
		})
	}
}

func TestPlan(t *testing.T) {
	w := setup(t)
	e, err := w.open("dev")
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Plan([]Change{{Key: "A", Value: "1"}, {Key: "B", Value: "nuevo"}, {Key: "C", Value: "3"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Create, "") != "C" || strings.Join(p.Update, "") != "B" || len(p.Delete) != 0 {
		t.Fatalf("%+v", p)
	}
	if err := e.Apply(context.Background(), p, "dev"); err != nil {
		t.Fatal(err)
	}
	up := w.batch.Update[0]
	s, err := w.ref.OpenSecret(w.key, up.Ciphertext, up.ID, up.Version)
	if err != nil || up.Version != 5 || s.Value != "nuevo" || s.Comment != "c" || len(s.Tags) != 1 {
		t.Fatalf("debe conservar etiquetas y comentario: %+v %v", s, err)
	}
	if w.batch.KeyVersion != 3 || w.batch.Confirm != "dev" {
		t.Fatalf("%+v", w.batch)
	}
	if p, err = e.Plan([]Change{{Key: "A", Delete: true}}); err != nil || len(p.batch.Delete) != 1 {
		t.Fatal(p, err)
	}
	if _, err = e.Plan([]Change{{Key: "Z", Delete: true}}); err == nil {
		t.Fatal("borrar algo que no existe debe avisar")
	}
}

func TestOpenToken(t *testing.T) {
	ref := crypto.EnvRef{Org: uuid.New(), Project: uuid.New(), Env: uuid.New(), KeyVersion: 2}
	key, id := crypto.Random(32), uuid.New()
	tok := &crypto.Token{PublicID: "pub", AuthSecret: "secreto", WrapKey: crypto.Random(32)}
	ct, err := ref.SealSecret(key, id, 1, crypto.Secret{Key: "A", Value: "1"})
	if err != nil {
		t.Fatal(err)
	}
	out := client.TokenEnvironment{OrgID: ref.Org, ProjectID: ref.Project, EnvironmentID: ref.Env, Slug: "dev", KeyVersion: 2, WrappedKey: tok.SealEnvKey(key, ref), Secrets: []client.Secret{{ID: id, Version: 1, Ciphertext: ct}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer zek_st_pub.secreto" {
			t.Error("la clave del token no debe viajar:", r.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	api, err := client.New(srv.URL, "", tok.Bearer(), "test")
	if err != nil {
		t.Fatal(err)
	}
	e, err := OpenToken(context.Background(), api, tok)
	if err != nil || e.Find("A").Value != "1" {
		t.Fatal(e, err)
	}
	out.EnvironmentID = uuid.New() // otro entorno con la misma clave envuelta
	if _, err := OpenToken(context.Background(), api, tok); !errors.Is(err, crypto.ErrIntegrity) {
		t.Fatal(err)
	}
}
