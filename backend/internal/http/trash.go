package http

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

// TrashDays es lo que dura un secreto borrado antes de desaparecer del todo.
const TrashDays = 30

func (s *Server) listTrash(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		rows, err := q.ListTrash(r.Context(), db.ListTrashParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, map[string]any{"id": x.ID, "version": x.CurrentVersion, "ciphertext": x.Ciphertext,
				"deleted_at": x.DeletedAt, "deleted_by": x.DeletedByName, "purge_at": x.DeletedAt.AddDate(0, 0, TrashDays)})
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"trash": true, "count": len(rows)}})
	})
	return out, err
}

// purgeTrash borra para siempre. No cambia lo que reciben los programas, así
// que no pasa por aprobación, pero solo puede hacerlo quien administra.
func (s *Server) purgeTrash(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		IDs     []uuid.UUID `json:"ids"`
		Confirm string      `json:"confirm"`
	}](r)
	if err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 || len(in.IDs) > 1000 {
		return nil, domain.Invalid("Una operación admite entre 1 y 1000 secretos.")
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if _, err := lockEnv(r, q, o.org.ID, a.ProjectID, env, in.Confirm); err != nil {
			return err
		}
		ids, err := q.PurgeSecrets(r.Context(), db.PurgeSecretsParams{OrgID: o.org.ID, EnvironmentID: env, Ids: in.IDs})
		if err != nil {
			return err
		}
		if len(ids) != len(in.IDs) {
			return domain.ErrStale
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretPurged, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"secrets": ids}})
	})
}

// PurgeExpiredTrash borra lo que lleva más de TrashDays en la papelera.
func (s *Server) PurgeExpiredTrash(ctx context.Context) error {
	before := time.Now().AddDate(0, 0, -TrashDays)
	var orgs []uuid.UUID
	err := s.store.Tx(ctx, database.Scope{}, func(q *db.Queries) (err error) {
		orgs, err = q.ExpiredTrashOrgs(ctx, before)
		return err
	})
	if err != nil {
		return err
	}
	for _, org := range orgs {
		err := s.store.Tx(ctx, database.Scope{OrgID: org}, func(q *db.Queries) error {
			rows, err := q.PurgeExpired(ctx, db.PurgeExpiredParams{OrgID: org, Before: before})
			if err != nil {
				return err
			}
			type place struct{ project, env uuid.UUID }
			byEnv := map[place][]uuid.UUID{}
			for _, x := range rows {
				p := place{x.ProjectID, x.EnvironmentID}
				byEnv[p] = append(byEnv[p], x.ID)
			}
			for p, ids := range byEnv {
				if err := domain.Record(ctx, q, org, domain.Actor{Type: "system", Name: "zek-server", Source: "system"},
					domain.Event{Action: domain.ActSecretPurged, ResourceType: "environment", ResourceID: p.env.String(), ProjectID: &p.project, EnvironmentID: &p.env, Metadata: map[string]any{"secrets": ids, "reason": "expired"}}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// KeepTrashClean limpia la papelera al arrancar y cada hora hasta que ctx acabe.
func (s *Server) KeepTrashClean(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := s.PurgeExpiredTrash(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("no se pudo limpiar la papelera", "err", database.Describe(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
