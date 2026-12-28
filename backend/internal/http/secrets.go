package http

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

type secretBatch struct {
	KeyVersion int32  `json:"key_version"`
	Confirm    string `json:"confirm"`
	Create     []struct {
		ID         uuid.UUID `json:"id"`
		Ciphertext []byte    `json:"ciphertext"`
	} `json:"create"`
	Update []struct {
		ID         uuid.UUID `json:"id"`
		Version    int32     `json:"version"` // la nueva: actual + 1
		Ciphertext []byte    `json:"ciphertext"`
	} `json:"update"`
	Delete  []uuid.UUID `json:"delete"`
	Restore []uuid.UUID `json:"restore"` // de la papelera
}

func (b *secretBatch) validate() error {
	n := len(b.Create) + len(b.Update) + len(b.Delete) + len(b.Restore)
	if n == 0 || n > 1000 {
		return domain.Invalid("Una operación admite entre 1 y 1000 secretos.")
	}
	for _, c := range b.Create {
		if err := newID(c.ID); err != nil {
			return err
		}
		if err := domain.CheckCiphertext(c.Ciphertext); err != nil {
			return err
		}
	}
	for _, c := range b.Update {
		if c.Version < 2 {
			return domain.Invalid("Versión no válida.")
		}
		if err := domain.CheckCiphertext(c.Ciphertext); err != nil {
			return err
		}
	}
	return nil
}

// applyBatch ejecuta altas, cambios, bajas y restauraciones de forma atómica.
// Si el cambio viene de una propuesta aprobada, su autoría es de quien la hizo.
func (s *Server) applyBatch(r *http.Request, q *db.Queries, org, project, env uuid.UUID, b *secretBatch, from *db.ChangeRequest) error {
	ctx, actor := r.Context(), s.actor(r)
	e, err := lockEnv(r, q, org, project, env, b.Confirm)
	if err != nil {
		return err
	}
	author := actor
	if from != nil {
		author = domain.Actor{Type: "user", ID: from.ProposedBy, Name: from.ProposedName}
	} else if e.RequireApproval {
		return domain.ErrApproval
	}
	if e.KeyVersion != b.KeyVersion {
		return domain.ErrStale // se rotó la clave: hay que volver a cifrar
	}
	version := func(id uuid.UUID, v int32, ct []byte) error {
		return q.InsertSecretVersion(ctx, db.InsertSecretVersionParams{OrgID: org, SecretID: id, Version: v, KeyVersion: b.KeyVersion, Ciphertext: ct, AuthorType: author.Type, AuthorID: author.ID, AuthorName: author.Name})
	}
	record := func(action string, id uuid.UUID, meta map[string]any) error {
		if from != nil {
			meta["change"], meta["proposed_by"] = from.ID, from.ProposedName
		}
		return domain.Record(ctx, q, org, actor, domain.Event{Action: action, ResourceType: "secret", ResourceID: id.String(), ProjectID: &project, EnvironmentID: &env, Metadata: meta})
	}
	for _, c := range b.Create {
		if err := q.CreateSecret(ctx, db.CreateSecretParams{ID: c.ID, OrgID: org, ProjectID: project, EnvironmentID: env}); err != nil {
			return uniqueID(err)
		}
		if err := version(c.ID, 1, c.Ciphertext); err != nil {
			return err
		}
	}
	for _, c := range b.Update {
		n, err := q.BumpSecret(ctx, db.BumpSecretParams{Version: c.Version, OrgID: org, EnvironmentID: env, ID: c.ID})
		if err != nil {
			return err
		}
		if n != 1 {
			return domain.ErrStale
		}
		if err := version(c.ID, c.Version, c.Ciphertext); err != nil {
			return err
		}
	}
	for _, id := range b.Delete {
		n, err := q.TrashSecret(ctx, db.TrashSecretParams{DeletedByName: author.Name, OrgID: org, EnvironmentID: env, ID: id})
		if err != nil {
			return err
		}
		if n != 1 {
			return domain.ErrStale
		}
	}
	for _, id := range b.Restore {
		n, err := q.RestoreSecret(ctx, db.RestoreSecretParams{OrgID: org, EnvironmentID: env, ID: id})
		if err != nil {
			return err
		}
		if n != 1 {
			return domain.ErrStale
		}
	}
	if err := q.TouchProject(ctx, db.TouchProjectParams{OrgID: org, ID: project}); err != nil {
		return err
	}
	for _, c := range b.Create {
		if err := record(domain.ActSecretCreated, c.ID, map[string]any{"version": 1}); err != nil {
			return err
		}
	}
	for _, c := range b.Update {
		if err := record(domain.ActSecretUpdated, c.ID, map[string]any{"version": c.Version}); err != nil {
			return err
		}
	}
	for _, id := range b.Delete {
		if err := record(domain.ActSecretDeleted, id, map[string]any{}); err != nil {
			return err
		}
	}
	for _, id := range b.Restore {
		if err := record(domain.ActSecretRestored, id, map[string]any{}); err != nil {
			return err
		}
	}
	return nil
}

func secretsJSON(rows []db.ListSecretsRow) []map[string]any {
	out := []map[string]any{}
	for _, x := range rows {
		out = append(out, map[string]any{"id": x.ID, "version": x.CurrentVersion, "key_version": x.KeyVersion, "ciphertext": x.Ciphertext,
			"author": x.AuthorName, "author_type": x.AuthorType, "created_at": x.CreatedAt, "updated_at": x.UpdatedAt})
	}
	return out
}

// wrapJSON incluye la identidad de quien firmó, para que el cliente la compruebe.
func wrapJSON(r *http.Request, q *db.Queries, w *db.EnvironmentKeyWrap) (map[string]any, error) {
	from, err := q.GetSigner(r.Context(), w.WrappedBy)
	return map[string]any{"key_version": w.KeyVersion, "ephemeral_key": w.EphemeralKey, "ciphertext": w.Ciphertext, "signature": w.Signature,
		"signer": map[string]any{"id": from.ID, "username": from.Username, "enc_public_key": from.EncPublicKey, "sign_public_key": from.SignPublicKey}}, err
}

func (s *Server) listSecrets(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: env})
		if err != nil {
			return err
		}
		w, err := a.RequireRead(r.Context(), q, env)
		if err != nil {
			return err
		}
		rows, err := q.ListSecrets(r.Context(), db.ListSecretsParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		wj, err := wrapJSON(r, q, w)
		if err != nil {
			return err
		}
		out = map[string]any{"key_version": e.KeyVersion, "wrap": wj, "secrets": secretsJSON(rows)}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"count": len(rows)}})
	})
	return out, err
}

func (s *Server) batchSecrets(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[secretBatch](r)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if err := a.RequireWrite(r.Context(), q, env); err != nil {
			return err
		}
		return s.applyBatch(r, q, o.org.ID, a.ProjectID, env, in, nil)
	})
}

func (s *Server) secretVersions(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "secretID")
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	err = s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if _, err := a.RequireRead(r.Context(), q, env); err != nil {
			return err
		}
		if _, err := q.GetSecret(r.Context(), db.GetSecretParams{OrgID: o.org.ID, EnvironmentID: env, ID: id}); err != nil {
			return err
		}
		rows, err := q.ListSecretVersions(r.Context(), db.ListSecretVersionsParams{OrgID: o.org.ID, SecretID: id})
		if err != nil {
			return err
		}
		for _, v := range rows {
			out = append(out, map[string]any{"version": v.Version, "key_version": v.KeyVersion, "ciphertext": v.Ciphertext, "author": v.AuthorName, "author_type": v.AuthorType, "created_at": v.CreatedAt})
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "secret", ResourceID: id.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"history": true, "count": len(rows)}})
	})
	return out, err
}

// rotationMaterial devuelve todo lo que el navegador necesita para rotar.
func (s *Server) rotationMaterial(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: env})
		if err != nil {
			return err
		}
		w, err := a.RequireRead(r.Context(), q, env)
		if err != nil {
			return err
		}
		rows, err := q.ListEnvVersions(r.Context(), db.ListEnvVersionsParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		holders, err := q.ListEnvWrapUsers(r.Context(), db.ListEnvWrapUsersParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		versions := []map[string]any{}
		for _, v := range rows {
			versions = append(versions, map[string]any{"id": v.SecretID, "version": v.Version, "key_version": v.KeyVersion, "ciphertext": v.Ciphertext, "current": v.Version == v.CurrentVersion})
		}
		alive, err := q.ListRotatableTokens(r.Context(), db.ListRotatableTokensParams{OrgID: o.org.ID, EnvironmentID: env})
		if err != nil {
			return err
		}
		tokens := []map[string]any{}
		for _, t := range alive {
			x := map[string]any{"id": t.ID, "public_id": t.PublicID, "name": t.Name, "enc_public_key": t.EncPublicKey, "key_signature": t.KeySignature, "signer": nil}
			if t.CreatedBy != nil {
				x["signer"] = map[string]any{"id": t.CreatedBy, "username": t.Username, "enc_public_key": t.CreatorEncKey, "sign_public_key": t.CreatorSignKey}
			}
			tokens = append(tokens, x)
		}
		wj, err := wrapJSON(r, q, w)
		if err != nil {
			return err
		}
		out = map[string]any{"key_version": e.KeyVersion, "wrap": wj, "versions": versions, "holders": holders, "tokens": tokens}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActSecretRead, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"rotation": true, "count": len(rows)}})
	})
	return out, err
}

func (s *Server) rotate(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[domain.Rotation](r)
	if err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if in.EnvironmentID != env {
			return domain.Invalid("El entorno no coincide.")
		}
		return s.rotateTx(r, q, o, a, *in)
	})
}
