package client

import (
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseServer(t *testing.T) {
	for in, want := range map[string]string{
		"https://Zek.Test/":          "https://zek.test",
		"https://zek.test:8443":      "https://zek.test:8443",
		"http://localhost:8080":      "http://localhost:8080",
		"http://[::1]:80":            "http://[::1]:80",
		"http://zek.test":            "",
		"http://localhost.evil.test": "",
		"https://ana:x@zek.test":     "",
		"https://zek.test/ruta":      "",
		"https://zek.test?x=1":       "",
		"zek.test":                   "",
		"file:///etc/passwd":         "",
		"":                           "",
	} {
		got, err := ParseServer(in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

func TestClean(t *testing.T) {
	if got := Clean("a\x1b[31mb\r\n\u202ec\u009bñ"); got != "a[31mbcñ" {
		t.Fatalf("%q", got)
	}
}

// Sin la autoridad correcta no se envía nada, y no hay opción para saltárselo.
func TestTLS(t *testing.T) {
	var auth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		w.Header().Set(apiHeader, "2")
		if r.URL.Path == "/api/v1/redirige" {
			http.Redirect(w, r, "https://otro.test/", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()

	c, err := New(srv.URL, "", "credencial", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), http.MethodGet, "/x", nil, nil); err == nil || auth != "" {
		t.Fatalf("aceptó un certificado desconocido: %v %q", err, auth)
	}

	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err = New(srv.URL, ca, "credencial", "test"); err != nil {
		t.Fatal(err)
	}
	var out struct{ OK bool }
	if err := c.Do(context.Background(), http.MethodGet, "/x", nil, &out); err != nil || !out.OK || auth != "Bearer credencial" {
		t.Fatal(err, out, auth)
	}
	if err := c.Do(context.Background(), http.MethodGet, "/redirige", nil, nil); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatal("no debe seguir redirecciones:", err)
	}
}

func TestNotModified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(apiHeader, "2")
		if r.Header.Get("If-None-Match") == `"uno"` || r.URL.Path == "/api/v1/raro" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"uno"`)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	c, err := New(srv.URL, "", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// Un 304 que nadie ha pedido no es un éxito.
	if err := c.Do(t.Context(), http.MethodGet, "/raro", nil, nil); err == nil || errors.Is(err, ErrNotModified) {
		t.Fatal(err)
	}
	if err := c.Do(t.Context(), http.MethodGet, "/x", nil, nil); err != nil || c.ETag != `"uno"` {
		t.Fatal(err, c.ETag)
	}
	if err := c.Do(t.Context(), http.MethodGet, "/x", nil, nil); !errors.Is(err, ErrNotModified) || c.ETag != `"uno"` {
		t.Fatal(err, c.ETag)
	}
	c.ETag, c.MaxBody = "", 4
	if err := c.Do(t.Context(), http.MethodGet, "/x", nil, nil); err == nil {
		t.Fatal("aceptó una respuesta demasiado grande")
	}
}

// Con un servidor de otra versión se para en la primera respuesta, sin fingir
// que lo pedido se hizo.
func TestOldServer(t *testing.T) {
	reply, version := "", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(apiHeader) != "2" {
			t.Error("falta la versión de la API")
		}
		if version != "" {
			w.Header().Set(apiHeader, version)
		}
		if strings.HasSuffix(r.URL.Path, "/404") {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	c, err := New(srv.URL, "", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	do := func(path string) error { return c.Do(context.Background(), http.MethodGet, path, nil, nil) }

	reply = `{"error":"not_found","message":"No existe"}`
	if err := do("/x"); !errors.Is(err, ErrOldServer) {
		t.Error(err)
	}
	if err := do("/404"); !errors.Is(err, ErrOldServer) {
		t.Error(err)
	}
	version = "2"
	if err := do("/x"); err != nil {
		t.Error(err)
	}
	if err := do("/404"); !IsCode(err, "not_found") {
		t.Error(err)
	}
	version, reply = "", "<h1>Mantenimiento</h1>" // un proxy, no Zek
	if err := do("/404"); err == nil || !strings.Contains(err.Error(), "¿Es un servidor de Zek?") {
		t.Error(err)
	}
}
