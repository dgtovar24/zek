package http

import (
	"net/http"
	"strconv"

	"github.com/dgtovar24/zek/backend/internal/domain"
)

// apiVersion sube cuando un cambio de la API o del cifrado impide que un
// cliente de la versión anterior funcione bien. La app de escritorio lleva la
// web dentro y puede no coincidir con el servidor: así sabe avisar.
const apiVersion = 2

const apiHeader = "X-Zek-Api"

var errOldClient = &domain.Error{Status: http.StatusBadRequest, Code: "client_outdated", Message: "Este programa es más antiguo que el servidor de Zek. Actualízalo: https://github.com/dgtovar24/zek/releases/latest"}

// sameAPI anuncia la versión de la API y no atiende a una CLI anterior: la de la
// 1.0.0 entregaría sin resolver las referencias entre secretos. Una CLI más
// nueva que el servidor se detiene sola al leer la cabecera.
func (s *Server) sameAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(apiHeader, strconv.Itoa(apiVersion))
		if r.Header.Get("X-Zek-Client") == "cli" {
			if v, _ := strconv.Atoi(r.Header.Get(apiHeader)); v < apiVersion {
				s.fail(w, r, errOldClient)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
