package keyring

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	native "github.com/zalando/go-keyring"
)

const server = "https://zek.test"

func session() *Session {
	return &Session{Server: server, Username: "ana", Token: "zek_sess_secreto", MasterKey: bytes.Repeat([]byte{7}, 32)}
}

func check(t *testing.T, s *Store) {
	t.Helper()
	got, err := s.Load(server)
	if err != nil || got.Token != "zek_sess_secreto" || !bytes.Equal(got.MasterKey, session().MasterKey) {
		t.Fatalf("no se recupera la sesión: %v %v", got, err)
	}
	if _, err := s.Load("https://otro.test"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("otro servidor no debe tener sesión: %v", err)
	}
}

func TestNative(t *testing.T) {
	native.MockInit()
	s := &Store{Dir: t.TempDir()}
	if in, err := s.Save(session()); err != nil || !in {
		t.Fatal(in, err)
	}
	check(t, s)
	if _, err := os.Stat(s.path(server)); err == nil {
		t.Fatal("con llavero no debe haber archivo")
	}
	if err := s.Delete(server); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(server); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
}

func TestFile(t *testing.T) {
	native.MockInitWithError(native.ErrUnsupportedPlatform)
	for name, s := range map[string]*Store{
		"clave en RAM":   {Dir: t.TempDir(), RuntimeDir: t.TempDir()},
		"clave en disco": {Dir: t.TempDir()},
		"con frase":      {Dir: t.TempDir(), Passphrase: "frase larga"},
	} {
		t.Run(name, func(t *testing.T) {
			if in, err := s.Save(session()); err != nil || in {
				t.Fatal(in, err)
			}
			check(t, s)
			raw, err := os.ReadFile(s.path(server))
			if err != nil || bytes.Contains(raw, []byte("zek_sess")) || bytes.Contains(raw, []byte("ana")) {
				t.Fatal("el archivo no está cifrado", err)
			}
			if err := os.Chmod(s.path(server), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Load(server); err == nil || errors.Is(err, ErrNoSession) {
				t.Fatal("debe rechazar permisos abiertos:", err)
			}
			if err := s.Delete(server); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFileKeyLost(t *testing.T) {
	native.MockInitWithError(native.ErrUnsupportedPlatform)
	s := &Store{Dir: t.TempDir(), RuntimeDir: t.TempDir()}
	if _, err := s.Save(session()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(s.RuntimeDir, "zek")); err != nil { // reinicio
		t.Fatal(err)
	}
	if _, err := s.Load(server); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	p := &Store{Dir: t.TempDir(), Passphrase: "buena"}
	if _, err := p.Save(session()); err != nil {
		t.Fatal(err)
	}
	p.Passphrase = "mala"
	if _, err := p.Load(server); err == nil || errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
}
