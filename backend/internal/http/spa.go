package http

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/dgtovar24/zek/backend/internal/auth"
)

const noncePlaceholder = "__ZEK_CSP_NONCE__"

// spa sirve los archivos estáticos. Las rutas de la aplicación devuelven
// index.html con un nonce nuevo para los estilos que inyecta Emotion.
func (s *Server) spa() http.HandlerFunc {
	root := http.Dir(s.cfg.WebDir)
	files := http.FileServer(root)
	index, err := os.ReadFile(filepath.Join(s.cfg.WebDir, "index.html"))
	if err != nil {
		s.log.Warn("sin interfaz web: no se encontró index.html", "dir", s.cfg.WebDir)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			if strings.HasSuffix(r.URL.Path, "/") {
				http.NotFound(w, r) // sin listado de directorios
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			// Un worker usa la CSP de su propia respuesta, y el de Argon2id compila WASM.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; frame-ancestors 'none'")
			files.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" && !strings.Contains(r.URL.Path, "..") {
			if f, err := root.Open(r.URL.Path); err == nil {
				st, err := f.Stat()
				_ = f.Close()
				if err == nil && !st.IsDir() {
					files.ServeHTTP(w, r)
					return
				}
			}
		}
		if index == nil {
			http.NotFound(w, r)
			return
		}
		nonce := auth.RandomToken()
		csp := "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'nonce-" + nonce + "'; img-src 'self' data:; " +
			"font-src 'self'; connect-src 'self'; worker-src 'self'; manifest-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
		if s.cfg.PublicURL.Scheme == "https" {
			csp += "; upgrade-insecure-requests"
		}
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(bytes.ReplaceAll(index, []byte(noncePlaceholder), []byte(nonce)))
	}
}
