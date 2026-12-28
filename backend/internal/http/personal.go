package http

import (
	"encoding/binary"
	"net/http"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

// personalAAD es el contexto autenticado del bloque de valores personales.
func personalAAD(org, project, env, user uuid.UUID, version int32) []byte {
	b := []byte("zek-v1-personal\x00")
	for _, id := range []uuid.UUID{org, project, env, user} {
		b = append(b, id[:]...)
	}
	return binary.BigEndian.AppendUint32(b, uint32(version)) // #nosec G115 -- validado como positivo
}

// getPersonal devuelve los valores personales de quien pregunta. Nadie más
// puede pedirlos y el servidor no puede abrirlos.
func (s *Server) getPersonal(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]any{"version": 0}
	err := s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		p, err := q.GetPersonal(r.Context(), db.GetPersonalParams{OrgID: o.org.ID, EnvironmentID: env, UserID: a.UserID})
		if database.IsNotFound(err) {
			return nil
		} else if err != nil {
			return err
		}
		out = map[string]any{"version": p.Version, "ephemeral_key": p.EphemeralKey, "ciphertext": p.Ciphertext, "signature": p.Signature}
		return nil
	})
	return out, err
}

func (s *Server) putPersonal(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Version      int32  `json:"version"` // la nueva: actual + 1
		EphemeralKey []byte `json:"ephemeral_key"`
		Ciphertext   []byte `json:"ciphertext"`
		Signature    []byte `json:"signature"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Version < 1 || len(in.EphemeralKey) != 32 {
		return nil, domain.Invalid("Los valores personales no tienen el formato esperado.")
	}
	if err := domain.CheckCiphertext(in.Ciphertext); err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		if !a.Member {
			return domain.Conflict("not_member", "Añádete primero como miembro del proyecto.")
		}
		if !auth.Verify(o.p.user.SignPublicKey, in.Signature, personalAAD(o.org.ID, a.ProjectID, env, a.UserID, in.Version), in.EphemeralKey, in.Ciphertext) {
			return domain.Invalid("La firma de los valores personales no es válida.")
		}
		var n int64
		var err error
		if in.Version == 1 {
			n, err = q.CreatePersonal(r.Context(), db.CreatePersonalParams{OrgID: o.org.ID, ProjectID: a.ProjectID, EnvironmentID: env, UserID: a.UserID,
				EphemeralKey: in.EphemeralKey, Ciphertext: in.Ciphertext, Signature: in.Signature})
		} else {
			n, err = q.UpdatePersonal(r.Context(), db.UpdatePersonalParams{Version: in.Version, EphemeralKey: in.EphemeralKey, Ciphertext: in.Ciphertext, Signature: in.Signature,
				OrgID: o.org.ID, EnvironmentID: env, UserID: a.UserID})
		}
		if err != nil {
			return err
		}
		if n != 1 {
			return domain.ErrStale
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActPersonalUpdated, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env})
	})
}
