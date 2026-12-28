// Package http expone la API REST y sirve la SPA.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/cache"
	"github.com/dgtovar24/zek/backend/internal/config"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

const (
	defaultBody = 1 << 20  // 1 MiB
	batchBody   = 8 << 20  // importaciones de .env
	rotateBody  = 64 << 20 // re-cifrado de un entorno completo
)

// Server atiende las peticiones HTTP.
type Server struct {
	cfg   *config.Config
	store *database.Store
	cache *cache.Cache
	keys  *auth.Keys
	wa    *webauthn.WebAuthn
	log   *slog.Logger
}

// New construye el servidor.
func New(cfg *config.Config, store *database.Store, c *cache.Cache, log *slog.Logger) (*Server, error) {
	keys, err := auth.NewKeys(cfg.ServerSecret)
	if err != nil {
		return nil, err
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          cfg.PublicURL.Hostname(),
		RPDisplayName: "Zek",
		RPOrigins:     []string{cfg.PublicURL.Scheme + "://" + cfg.PublicURL.Host},
	})
	if err != nil {
		return nil, err
	}
	return &Server{cfg, store, c, keys, wa, log}, nil
}

// errNotModified responde 304: el cliente ya tiene esa misma respuesta.
var errNotModified = errors.New("sin cambios")

// handler devuelve el cuerpo JSON de la respuesta, o nil para un 204.
type handler func(w http.ResponseWriter, r *http.Request) (any, error)

func (s *Server) h(limit int64, fn handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		body, err := fn(w, r)
		if errors.Is(err, errNotModified) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if body == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var de *domain.Error
	if !errors.As(err, &de) {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			de = &domain.Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "La petición es demasiado grande."}
		case database.IsNotFound(err):
			de = domain.ErrNotFound
		case errors.Is(err, context.Canceled):
			return
		default:
			s.log.ErrorContext(r.Context(), "error interno", "route", route(r), "error", database.Describe(err))
			de = &domain.Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Error interno del servidor."}
		}
	}
	writeJSON(w, de.Status, map[string]string{"error": de.Code, "message": de.Message})
}

// decode lee un cuerpo JSON estricto: sin campos desconocidos ni datos de más.
func decode[T any](r *http.Request) (*T, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, &domain.Error{Status: http.StatusUnsupportedMediaType, Code: "invalid", Message: "Se esperaba application/json."}
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	v := new(T)
	if err := d.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, err
		}
		return nil, domain.Invalid("El cuerpo de la petición no es válido.")
	}
	if d.More() {
		return nil, domain.Invalid("El cuerpo de la petición no es válido.")
	}
	return v, nil
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

// newID valida un identificador generado por el cliente. Los genera el cliente
// porque forman parte del AAD y hay que conocerlos antes de cifrar.
func newID(id uuid.UUID) error {
	if id.Version() != 7 {
		return domain.Invalid("El identificador debe ser un UUIDv7.")
	}
	return nil
}

// text valida un texto visible: longitud en caracteres y sin controles, que
// PostgreSQL rechazaría o que confundirían a quien lea la auditoría.
func text(field, v string, minLen, maxLen int) error {
	if utf8.RuneCountInString(strings.TrimSpace(v)) < minLen || utf8.RuneCountInString(v) > maxLen {
		return domain.Invalid(field + ": longitud no válida.")
	}
	if strings.ContainsFunc(v, func(c rune) bool { return unicode.IsControl(c) && c != '\n' && c != '\r' && c != '\t' }) {
		return domain.Invalid(field + ": contiene caracteres no permitidos.")
	}
	return nil
}

func parseCIDRs(list []string) ([]netip.Prefix, error) {
	if len(list) > 100 {
		return nil, domain.Invalid("Demasiadas direcciones IP.")
	}
	out := []netip.Prefix{}
	for _, v := range list {
		v = strings.TrimSpace(v)
		p, err := netip.ParsePrefix(v)
		if err != nil {
			a, err2 := netip.ParseAddr(v)
			if err2 != nil {
				return nil, domain.Invalid("«" + v + "» no es una IP ni un rango CIDR.")
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func ipAllowed(ip string, list []netip.Prefix) bool {
	if len(list) == 0 {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Handler construye el router. Cada grupo declara su autenticación, su límite
// de tamaño y su ámbito; los permisos por rol se comprueban en cada handler
// dentro de la transacción con RLS.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(s.recoverer, s.clientInfo, s.accessLog, s.securityHeaders)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if s.store.Ping(ctx) != nil || s.cache.Ping(ctx) != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(noStore, s.sameOrigin, s.sameAPI)
		r.NotFound(s.h(defaultBody, func(http.ResponseWriter, *http.Request) (any, error) { return nil, domain.ErrNotFound }))

		// Público. Límites por IP y por usuario dentro de cada handler.
		r.Get("/status", s.h(defaultBody, s.status))
		r.Post("/auth/bootstrap", s.h(defaultBody, s.bootstrap))
		r.Post("/auth/prelogin", s.h(defaultBody, s.prelogin))
		r.Post("/auth/login", s.h(defaultBody, s.login))
		r.Post("/auth/mfa/totp", s.h(defaultBody, s.mfaTOTP))
		r.Post("/auth/mfa/passkey/begin", s.h(defaultBody, s.mfaPasskeyBegin))
		r.Post("/auth/mfa/passkey/finish", s.h(defaultBody, s.mfaPasskeyFinish))
		r.Post("/auth/passkey/begin", s.h(defaultBody, s.passkeyBegin))
		r.Post("/auth/passkey/finish", s.h(defaultBody, s.passkeyFinish))
		r.Post("/auth/recover/begin", s.h(defaultBody, s.recoverBegin))
		r.Post("/auth/recover/finish", s.h(defaultBody, s.recoverFinish))
		r.Post("/auth/invitations/lookup", s.h(defaultBody, s.inviteLookup))
		r.Post("/auth/register", s.h(defaultBody, s.register))

		// Service Tokens: un único entorno.
		r.Group(func(r chi.Router) {
			r.Use(s.requireToken)
			r.Get("/token/environment", s.h(defaultBody, s.tokenEnvironment))
			r.Post("/token/secrets", s.h(batchBody, s.tokenBatch))
		})

		// Sesión de usuario (cookie + CSRF en la web, Bearer en la CLI).
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Post("/auth/logout", s.h(defaultBody, s.logout))
			r.Get("/me", s.h(defaultBody, s.me))
			r.Patch("/me", s.h(defaultBody, s.updateMe))
			r.Post("/me/password", s.h(defaultBody, s.changePassword))
			r.Post("/me/recovery", s.h(defaultBody, s.regenerateRecovery))
			r.Post("/me/totp", s.h(defaultBody, s.totpBegin))
			r.Post("/me/totp/enable", s.h(defaultBody, s.totpEnable))
			r.Post("/me/totp/disable", s.h(defaultBody, s.totpDisable))
			r.Get("/me/passkeys", s.h(defaultBody, s.listPasskeys))
			r.Post("/me/passkeys/begin", s.h(defaultBody, s.passkeyRegisterBegin))
			r.Post("/me/passkeys/finish", s.h(defaultBody, s.passkeyRegisterFinish))
			r.Put("/me/passkeys/{passkeyID}/keys", s.h(defaultBody, s.setPasskeyKeys))
			r.Post("/me/passkeys/{passkeyID}/delete", s.h(defaultBody, s.deletePasskey))
			r.Get("/me/sessions", s.h(defaultBody, s.listSessions))
			r.Delete("/me/sessions/{sessionID}", s.h(defaultBody, s.revokeSession))
			r.Post("/me/sessions/revoke-others", s.h(defaultBody, s.revokeOtherSessions))
			r.Get("/me/pins", s.h(defaultBody, s.listPins))
			r.Put("/me/pins", s.h(defaultBody, s.putPins))
			r.Post("/me/invitations/accept", s.h(defaultBody, s.acceptInvitation))
			r.Post("/orgs", s.h(defaultBody, s.createOrg))

			r.Route("/orgs/{orgID}", func(r chi.Router) {
				r.Use(s.requireOrg)
				s.orgRoutes(r)
			})
		})
	})
	r.Get("/*", s.spa())
	return r
}

func (s *Server) orgRoutes(r chi.Router) {
	r.Get("/", s.h(defaultBody, s.getOrg))
	r.Patch("/", s.h(defaultBody, s.updateOrg))
	r.Post("/delete", s.h(defaultBody, s.deleteOrg))
	r.Get("/members", s.h(defaultBody, s.listOrgMembers))
	r.Patch("/members/{userID}", s.h(defaultBody, s.setOrgRole))
	r.Delete("/members/{userID}", s.h(defaultBody, s.removeOrgMember))
	r.Get("/invitations", s.h(defaultBody, s.listInvitations))
	r.Post("/invitations", s.h(defaultBody, s.createInvitation))
	r.Delete("/invitations/{invitationID}", s.h(defaultBody, s.revokeInvitation))
	r.Get("/audit", s.h(defaultBody, s.listAudit))
	r.Get("/audit/export", s.exportAudit)

	r.Get("/recovery", s.h(defaultBody, s.getQuorum))
	r.Post("/recovery", s.h(batchBody, s.createQuorum))
	r.Post("/recovery/delete", s.h(defaultBody, s.deleteQuorum))
	r.Post("/recovery/wraps", s.h(batchBody, s.addQuorumWraps))
	r.Get("/recovery/share", s.h(defaultBody, s.myQuorumShare))
	r.Post("/recovery/requests", s.h(defaultBody, s.createQuorumRequest))
	r.Post("/recovery/requests/{requestID}/approve", s.h(defaultBody, s.approveQuorumRequest))
	r.Get("/recovery/requests/{requestID}/material", s.h(defaultBody, s.quorumMaterial))
	r.Post("/recovery/requests/{requestID}/complete", s.h(batchBody, s.completeQuorumRequest))
	r.Delete("/recovery/requests/{requestID}", s.h(defaultBody, s.closeQuorumRequest))

	r.Get("/projects", s.h(defaultBody, s.listProjects))
	r.Post("/projects", s.h(defaultBody, s.createProject))
	r.Route("/projects/{projectID}", func(r chi.Router) {
		r.Get("/", s.h(defaultBody, s.getProject))
		r.Patch("/", s.h(defaultBody, s.updateProject))
		r.Post("/delete", s.h(defaultBody, s.deleteProject))
		r.Post("/environments", s.h(defaultBody, s.createEnvironment))
		r.Patch("/environments/{envID}", s.h(defaultBody, s.updateEnvironment))
		r.Post("/environments/{envID}/delete", s.h(defaultBody, s.deleteEnvironment))
		r.Get("/environments/{envID}/secrets", s.h(defaultBody, s.listSecrets))
		r.Post("/environments/{envID}/secrets", s.h(batchBody, s.batchSecrets))
		r.Get("/environments/{envID}/secrets/{secretID}/versions", s.h(defaultBody, s.secretVersions))
		r.Get("/environments/{envID}/trash", s.h(defaultBody, s.listTrash))
		r.Post("/environments/{envID}/trash/purge", s.h(defaultBody, s.purgeTrash))
		r.Get("/environments/{envID}/personal", s.h(defaultBody, s.getPersonal))
		r.Put("/environments/{envID}/personal", s.h(defaultBody, s.putPersonal))
		r.Get("/environments/{envID}/changes", s.h(defaultBody, s.listChanges))
		r.Post("/environments/{envID}/changes", s.h(batchBody, s.proposeChange))
		r.Post("/environments/{envID}/changes/{changeID}/approve", s.h(defaultBody, s.approveChange))
		r.Post("/environments/{envID}/changes/{changeID}/close", s.h(defaultBody, s.closeChange))
		r.Get("/environments/{envID}/rotation", s.h(defaultBody, s.rotationMaterial))
		r.Post("/environments/{envID}/rotation", s.h(rotateBody, s.rotate))
		r.Get("/members", s.h(defaultBody, s.listProjectMembers))
		r.Post("/members", s.h(defaultBody, s.addProjectMember))
		r.Patch("/members/{userID}", s.h(rotateBody, s.updateProjectMember))
		r.Post("/members/{userID}/revoke", s.h(rotateBody, s.revokeProjectMember))
		r.Post("/wraps", s.h(batchBody, s.approveWraps))
		r.Get("/tokens", s.h(defaultBody, s.listTokens))
		r.Post("/tokens", s.h(defaultBody, s.createToken))
		r.Delete("/tokens/{tokenID}", s.h(defaultBody, s.revokeToken))
	})
}

// orgTx abre una transacción con RLS para la organización de la ruta.
func (s *Server) orgTx(r *http.Request, fn func(q *db.Queries, o *orgCtx) error) error {
	o := orgFrom(r)
	return s.store.Tx(r.Context(), database.Scope{OrgID: o.org.ID, UserID: o.p.user.ID}, func(q *db.Queries) error { return fn(q, o) })
}

// projectTx añade la resolución del acceso al proyecto de la ruta.
func (s *Server) projectTx(r *http.Request, fn func(q *db.Queries, o *orgCtx, a *domain.Access) error) error {
	id, err := pathID(r, "projectID")
	if err != nil {
		return err
	}
	return s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		a, err := domain.ProjectAccess(r.Context(), q, o.org.ID, id, o.p.user.ID, o.role)
		if err != nil {
			return err
		}
		return fn(q, o, a)
	})
}
