package http

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

const maxChanges = 50 // propuestas abiertas por entorno

// listChanges devuelve las propuestas abiertas con sus bloques cifrados, para
// que quien las revise vea qué cambia.
func (s *Server) listChanges(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		rows, err := q.ListChanges(r.Context(), db.ListChangesParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		for _, c := range rows {
			out = append(out, map[string]any{"id": c.ID, "key_version": c.KeyVersion, "note": c.Note, "batch": json.RawMessage(c.Batch),
				"proposed_by": c.ProposedBy, "proposed_name": c.ProposedName, "created_at": c.CreatedAt})
		}
		if len(rows) == 0 {
			return nil
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"changes": len(rows)}})
	})
	return out, err
}

func (s *Server) proposeChange(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		ID    uuid.UUID   `json:"id"`
		Note  []byte      `json:"note"`
		Batch secretBatch `json:"batch"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := newID(in.ID); err != nil {
		return nil, err
	}
	if err := in.Batch.validate(); err != nil {
		return nil, err
	}
	if len(in.Note) == 0 {
		in.Note = nil
	} else if len(in.Note) < 28 || len(in.Note) > 4096 {
		return nil, domain.Invalid("El motivo es demasiado largo.")
	}
	in.Batch.Confirm = "" // confirma quien aprueba
	batch, err := json.Marshal(in.Batch)
	if err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if err := a.RequireWrite(r.Context(), q, env); err != nil {
			return err
		}
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: env})
		if err != nil {
			return err
		}
		if e.KeyVersion != in.Batch.KeyVersion {
			return domain.ErrStale
		}
		if !e.RequireApproval {
			return domain.Conflict("no_approval", "Este entorno ya no exige aprobación. Recarga y guarda el cambio directamente.")
		}
		open, err := q.ListChanges(r.Context(), db.ListChangesParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		if len(open) >= maxChanges {
			return domain.Conflict("too_many", "Hay demasiadas propuestas abiertas. Resuelve alguna antes de enviar otra.")
		}
		if err := q.CreateChange(r.Context(), db.CreateChangeParams{ID: in.ID, OrgID: o.org.ID, ProjectID: a.ProjectID, EnvironmentID: env, KeyVersion: e.KeyVersion,
			Note: in.Note, Batch: batch, ProposedBy: a.UserID, ProposedName: o.p.user.Username}); err != nil {
			return uniqueID(err)
		}
		return s.recordChange(r, q, o, a, env, domain.ActChangeProposed, in.ID, &in.Batch, "")
	})
}

func (s *Server) recordChange(r *http.Request, q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID, action string, id uuid.UUID, b *secretBatch, by string) error {
	meta := map[string]any{"create": len(b.Create), "update": len(b.Update), "delete": len(b.Delete), "restore": len(b.Restore)}
	if by != "" {
		meta["proposed_by"] = by
	}
	return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: action, ResourceType: "change", ResourceID: id.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: meta})
}

// withChange bloquea una propuesta abierta y la entrega a fn.
func (s *Server) withChange(r *http.Request, fn func(q *db.Queries, o *orgCtx, a *domain.Access, c *db.ChangeRequest, b *secretBatch) error) error {
	id, err := pathID(r, "changeID")
	if err != nil {
		return err
	}
	return s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		// Primero el entorno y luego la propuesta, como al rotar: así no se
		// bloquean entre sí.
		if _, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: env}); err != nil {
			return err
		}
		c, err := q.LockChange(r.Context(), db.LockChangeParams{OrgID: o.org.ID, EnvironmentID: env, ID: id})
		if err != nil {
			return err
		}
		b := new(secretBatch)
		if err := json.Unmarshal(c.Batch, b); err != nil {
			return err
		}
		return fn(q, o, a, &c, b)
	})
}

func (s *Server) approveChange(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[confirmation](r)
	if err != nil {
		return nil, err
	}
	return nil, s.withChange(r, func(q *db.Queries, o *orgCtx, a *domain.Access, c *db.ChangeRequest, b *secretBatch) error {
		if err := a.RequireWrite(r.Context(), q, c.EnvironmentID); err != nil {
			return err
		}
		if c.ProposedBy == a.UserID {
			return domain.Conflict("self", "Tu propuesta la tiene que aprobar otra persona.")
		}
		b.Confirm = in.Confirm
		if err := s.applyBatch(r, q, o.org.ID, a.ProjectID, c.EnvironmentID, b, c); err != nil {
			return err
		}
		if err := q.DeleteChange(r.Context(), db.DeleteChangeParams{OrgID: o.org.ID, ID: c.ID}); err != nil {
			return err
		}
		return s.recordChange(r, q, o, a, c.EnvironmentID, domain.ActChangeApproved, c.ID, b, c.ProposedName)
	})
}

// closeChange descarta una propuesta: la retira su autor o la rechaza otra
// persona con permiso de escritura.
func (s *Server) closeChange(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.withChange(r, func(q *db.Queries, o *orgCtx, a *domain.Access, c *db.ChangeRequest, b *secretBatch) error {
		action := domain.ActChangeWithdrawn
		if c.ProposedBy != a.UserID {
			action = domain.ActChangeRejected
			if err := a.RequireWrite(r.Context(), q, c.EnvironmentID); err != nil {
				return err
			}
		}
		if err := q.DeleteChange(r.Context(), db.DeleteChangeParams{OrgID: o.org.ID, ID: c.ID}); err != nil {
			return err
		}
		return s.recordChange(r, q, o, a, c.EnvironmentID, action, c.ID, b, c.ProposedName)
	})
}
