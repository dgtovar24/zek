// Package domain contiene las reglas de negocio: control de acceso por rol y
// entorno, rotación de claves y registro de auditoría encadenado.
package domain

import "net/http"

// Error es un error de negocio que puede mostrarse al cliente.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errores habituales.
var (
	ErrUnauthorized = &Error{http.StatusUnauthorized, "unauthorized", "Inicia sesión para continuar."}
	ErrForbidden    = &Error{http.StatusForbidden, "forbidden", "No tienes permiso para hacer esto."}
	ErrNotFound     = &Error{http.StatusNotFound, "not_found", "No existe o no tienes acceso."}
	ErrKeyPending   = &Error{http.StatusForbidden, "key_pending", "Un administrador debe aprobar tu clave para este entorno."}
	ErrApproval     = &Error{http.StatusConflict, "approval_required", "Este entorno exige que otra persona apruebe los cambios."}
	ErrStale        = &Error{http.StatusConflict, "stale", "Alguien cambió estos datos mientras trabajabas. Recarga y vuelve a intentarlo."}
)

// Invalid crea un error de validación.
func Invalid(message string) *Error { return &Error{http.StatusBadRequest, "invalid", message} }

// Conflict crea un error de conflicto.
func Conflict(code, message string) *Error { return &Error{http.StatusConflict, code, message} }
