package http

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

var publicIDRe = regexp.MustCompile(`^[A-Za-z0-9]{16,32}$`)

func (s *Server) listTokens(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		rows, err := q.ListTokens(r.Context(), db.ListTokensParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		for _, t := range rows {
			out = append(out, map[string]any{"id": t.ID, "public_id": t.PublicID, "environment_id": t.EnvironmentID, "name": t.Name, "can_write": t.CanWrite, "ip_allowlist": t.IpAllowlist,
				"created_at": t.CreatedAt, "expires_at": t.ExpiresAt, "last_used_at": t.LastUsedAt, "survives_rotation": t.SurvivesRotation, "created_by": t.CreatedByName})
		}
		return err
	})
	return out, err
}

// createToken recibe el hash del auth_secret y la clave de entorno envuelta con
// una wrap_key que el servidor nunca ve.
func (s *Server) createToken(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		PublicID      string    `json:"public_id"`
		EnvironmentID uuid.UUID `json:"environment_id"`
		Name          string    `json:"name"`
		CanWrite      bool      `json:"can_write"`
		AuthHash      []byte    `json:"auth_hash"`
		WrappedKey    []byte    `json:"wrapped_key"`
		KeyVersion    int32     `json:"key_version"`
		EncPublicKey  []byte    `json:"enc_public_key"`
		KeySignature  []byte    `json:"key_signature"`
		IPAllowlist   []string  `json:"ip_allowlist"`
		ExpiresInDays int       `json:"expires_in_days"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 64); err != nil {
		return nil, err
	}
	if !publicIDRe.MatchString(in.PublicID) || len(in.AuthHash) != 32 || len(in.WrappedKey) != 60 || len(in.EncPublicKey) != 32 {
		return nil, domain.Invalid("El token no tiene el formato esperado.")
	}
	if in.ExpiresInDays < 1 || in.ExpiresInDays > 365 {
		return nil, domain.Invalid("El token debe caducar entre 1 día y 1 año.")
	}
	cidrs, err := parseCIDRs(in.IPAllowlist)
	if err != nil {
		return nil, err
	}
	id := uuid.Must(uuid.NewV7())
	expires := time.Now().AddDate(0, 0, in.ExpiresInDays).UTC()
	err = s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: in.EnvironmentID})
		if err != nil {
			return err
		}
		if _, err := a.RequireRead(r.Context(), q, e.ID); err != nil {
			return err
		}
		if e.KeyVersion != in.KeyVersion {
			return domain.ErrStale
		}
		if !auth.Verify(o.p.user.SignPublicKey, in.KeySignature, domain.TokenKeyMessage(o.org.ID, a.ProjectID, e.ID, in.EncPublicKey, in.PublicID)) {
			return domain.Invalid("La firma de la clave del token no es válida.")
		}
		err = q.CreateToken(r.Context(), db.CreateTokenParams{ID: id, PublicID: in.PublicID, OrgID: o.org.ID, ProjectID: a.ProjectID, EnvironmentID: e.ID, Name: strings.TrimSpace(in.Name),
			CanWrite: in.CanWrite, AuthHash: in.AuthHash, WrappedKey: in.WrappedKey, KeyVersion: in.KeyVersion, EncPublicKey: in.EncPublicKey, KeySignature: in.KeySignature, IpAllowlist: cidrs, CreatedBy: &o.p.user.ID, ExpiresAt: expires})
		if err != nil {
			return uniqueID(err)
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActTokenCreated, ResourceType: "token", ResourceID: id.String(), ProjectID: &a.ProjectID, EnvironmentID: &e.ID,
			Metadata: map[string]any{"name": in.Name, "can_write": in.CanWrite, "expires_at": expires, "ip_allowlist": cidrs}})
	})
	return map[string]any{"id": id, "expires_at": expires}, err
}

func (s *Server) revokeToken(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "tokenID")
	if err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		n, err := q.RevokeToken(r.Context(), db.RevokeTokenParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActTokenRevoked, ResourceType: "token", ResourceID: id.String(), ProjectID: &a.ProjectID})
	})
}

// --------------------------------------------- Peticiones con Service Token

func (s *Server) tokenTx(r *http.Request, fn func(q *db.Queries, t *db.ServiceToken) error) error {
	t := tokenFrom(r)
	return s.store.Tx(r.Context(), database.Scope{OrgID: t.OrgID}, func(q *db.Queries) error { return fn(q, t) })
}

// tokenEnvironment entrega el entorno del token. Si el cliente ya tiene esa
// misma respuesta (If-None-Match), no la repite ni anota una lectura: así el
// operador de Kubernetes puede preguntar a menudo sin llenar la auditoría.
func (s *Server) tokenEnvironment(w http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.tokenTx(r, func(q *db.Queries, t *db.ServiceToken) error {
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: t.OrgID, ProjectID: t.ProjectID, ID: t.EnvironmentID})
		if err != nil {
			return err
		}
		p, err := q.GetProject(r.Context(), db.GetProjectParams{OrgID: t.OrgID, ID: t.ProjectID})
		if err != nil {
			return err
		}
		rows, err := q.ListSecrets(r.Context(), db.ListSecretsParams{OrgID: t.OrgID, EnvironmentID: e.ID})
		if err != nil {
			return err
		}
		rot, err := q.ListTokenLinks(r.Context(), db.ListTokenLinksParams{OrgID: t.OrgID, TokenID: t.ID})
		if err != nil {
			return err
		}
		links := []map[string]any{}
		for _, l := range rot {
			links = append(links, map[string]any{"key_version": l.KeyVersion, "ephemeral_key": l.EphemeralKey, "ciphertext": l.Ciphertext})
		}
		out = map[string]any{"org_id": t.OrgID, "project_id": t.ProjectID, "project_name": p.Name, "environment_id": e.ID, "environment_slug": e.Slug, "protected": e.Protected,
			"can_write": t.CanWrite, "key_version": e.KeyVersion, "wrapped_key": t.WrappedKey, "wrap_key_version": t.KeyVersion, "key_links": links, "require_approval": e.RequireApproval, "secrets": secretsJSON(rows)}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		etag := fmt.Sprintf(`"%x"`, sha256.Sum256(raw))
		// Un proxy que comprime puede haberlo marcado como débil.
		if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") == etag {
			return errNotModified
		}
		w.Header().Set("ETag", etag)
		return domain.Record(r.Context(), q, t.OrgID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "environment", ResourceID: e.ID.String(), ProjectID: &t.ProjectID, EnvironmentID: &e.ID, Metadata: map[string]any{"count": len(rows)}})
	})
	return out, err
}

func (s *Server) tokenBatch(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[secretBatch](r)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	return nil, s.tokenTx(r, func(q *db.Queries, t *db.ServiceToken) error {
		if !t.CanWrite {
			return domain.ErrForbidden
		}
		return s.applyBatch(r, q, t.OrgID, t.ProjectID, t.EnvironmentID, in, nil)
	})
}
