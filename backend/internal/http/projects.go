package http

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

type newEnvironment struct {
	ID        uuid.UUID            `json:"id"`
	Name      string               `json:"name"`
	Slug      string               `json:"slug"`
	Protected bool                 `json:"protected"`
	Approval  bool                 `json:"require_approval"`
	Wrap      domain.Wrap          `json:"wrap"`
	Recovery  *domain.RecoveryWrap `json:"recovery_wrap"`
}

func (e *newEnvironment) validate() error {
	if err := newID(e.ID); err != nil {
		return err
	}
	if e.Approval {
		return errNeedsTwo // recién creado solo tiene la clave una persona
	}
	return validEnv(e.Name, e.Slug)
}

func validEnv(name, slug string) error {
	if err := text("Nombre", name, 1, 64); err != nil {
		return err
	}
	if !slugRe.MatchString(slug) {
		return domain.Invalid("El identificador solo admite minúsculas, números y guiones (máximo 32).")
	}
	return nil
}

func (s *Server) listProjects(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		all := o.role == domain.RoleAdmin
		rows, err := q.ListProjects(r.Context(), db.ListProjectsParams{UserID: o.p.user.ID, OrgID: o.org.ID, AllProjects: all})
		for _, p := range rows {
			role := domain.RoleAdmin
			if !all {
				role = *p.Role
			}
			e := map[string]any{"id": p.ID, "name": p.Name, "description": p.Description, "created_at": p.CreatedAt, "updated_at": p.UpdatedAt,
				"role": role, "is_member": p.Role != nil, "environments": p.Environments, "secrets": p.Secrets, "members": p.Members}
			if role == domain.RoleAdmin {
				e["pending_keys"], e["rotations"] = p.PendingKeys, p.Rotations
			}
			e["changes"] = p.Changes
			out = append(out, e)
		}
		return err
	})
	return out, err
}

func (s *Server) createProject(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		ID           uuid.UUID        `json:"id"`
		Name         string           `json:"name"`
		Description  string           `json:"description"`
		Environments []newEnvironment `json:"environments"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := newID(in.ID); err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 128); err != nil {
		return nil, err
	}
	if err := text("Descripción", in.Description, 0, 1024); err != nil {
		return nil, err
	}
	if len(in.Environments) > 20 {
		return nil, domain.Invalid("Demasiados entornos.")
	}
	for i := range in.Environments {
		if err := in.Environments[i].validate(); err != nil {
			return nil, err
		}
	}
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		ctx, user := r.Context(), o.p.user.ID
		if err := q.CreateProject(ctx, db.CreateProjectParams{ID: in.ID, OrgID: o.org.ID, Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description), CreatedBy: &user}); err != nil {
			return uniqueID(err)
		}
		if _, err := q.AddProjectMember(ctx, db.AddProjectMemberParams{OrgID: o.org.ID, ProjectID: in.ID, UserID: user, Role: domain.RoleAdmin}); err != nil {
			return err
		}
		slugs := []string{}
		for _, e := range in.Environments {
			if err := insertEnvironment(r, q, o, in.ID, e); err != nil {
				return err
			}
			slugs = append(slugs, e.Slug)
		}
		return domain.Record(ctx, q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActProjectCreated, ResourceType: "project", ResourceID: in.ID.String(), ProjectID: &in.ID,
			Metadata: map[string]any{"name": in.Name, "environments": slugs}})
	})
	return map[string]any{"id": in.ID}, err
}

func uniqueID(err error) error {
	if database.IsUnique(err) {
		return domain.Conflict("exists", "Ya existe. Vuelve a intentarlo.")
	}
	return err
}

func insertEnvironment(r *http.Request, q *db.Queries, o *orgCtx, project uuid.UUID, e newEnvironment) error {
	err := q.CreateEnvironment(r.Context(), db.CreateEnvironmentParams{ID: e.ID, OrgID: o.org.ID, ProjectID: project, Name: strings.TrimSpace(e.Name), Slug: e.Slug, Protected: e.Protected, RequireApproval: e.Approval})
	if database.IsUnique(err) {
		return domain.Conflict("slug_taken", "Ya hay un entorno con el identificador «"+e.Slug+"».")
	} else if err != nil {
		return err
	}
	if e.Wrap.EnvironmentID != e.ID || e.Wrap.UserID != o.p.user.ID {
		return domain.Invalid("La clave del entorno debe venir envuelta para ti.")
	}
	if err := domain.StoreWrap(r.Context(), q, o.org.ID, project, 1, o.p.user.ID, e.Wrap); err != nil {
		return err
	}
	return domain.StoreRecoveryWrap(r.Context(), q, o.org.ID, project, e.ID, 1, e.Recovery)
}

func (s *Server) getProject(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out map[string]any
	err := s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		p, err := q.GetProject(r.Context(), db.GetProjectParams{OrgID: o.org.ID, ID: a.ProjectID})
		if err != nil {
			return err
		}
		envs, err := q.ListEnvironments(r.Context(), db.ListEnvironmentsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		perms, err := q.ListEnvPermissions(r.Context(), db.ListEnvPermissionsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		wraps, err := q.ListWraps(r.Context(), db.ListWrapsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		canWrite := map[uuid.UUID]bool{}
		readable := map[uuid.UUID]bool{}
		for _, x := range perms {
			if x.UserID == a.UserID {
				readable[x.EnvironmentID], canWrite[x.EnvironmentID] = true, x.CanWrite && a.Role == domain.RoleDeveloper
			}
		}
		hasKey := map[uuid.UUID]bool{}
		for _, x := range wraps {
			if x.UserID == a.UserID {
				hasKey[x.EnvironmentID] = true
			}
		}
		list := []map[string]any{}
		for _, e := range envs {
			if a.Role != domain.RoleAdmin && !readable[e.ID] {
				continue // ni siquiera se anuncia su existencia
			}
			list = append(list, map[string]any{"id": e.ID, "name": e.Name, "slug": e.Slug, "protected": e.Protected, "require_approval": e.RequireApproval, "changes": e.Changes, "key_version": e.KeyVersion,
				"rotation_required": e.RotationRequired, "secrets": e.Secrets, "has_key": hasKey[e.ID], "can_write": a.Role == domain.RoleAdmin || canWrite[e.ID]})
		}
		out = map[string]any{"id": p.ID, "name": p.Name, "description": p.Description, "created_at": p.CreatedAt, "updated_at": p.UpdatedAt,
			"role": a.Role, "is_member": a.Member, "environments": list}
		return nil
	})
	return out, err
}

func (s *Server) updateProject(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 128); err != nil {
		return nil, err
	}
	if err := text("Descripción", in.Description, 0, 1024); err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if err := q.UpdateProject(r.Context(), db.UpdateProjectParams{Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description), OrgID: o.org.ID, ID: a.ProjectID}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActProjectUpdated, ResourceType: "project", ResourceID: a.ProjectID.String(), ProjectID: &a.ProjectID, Metadata: map[string]any{"name": in.Name}})
	})
}

type confirmation struct {
	Confirm string `json:"confirm"`
}

func (s *Server) deleteProject(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[confirmation](r)
	if err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		p, err := q.GetProject(r.Context(), db.GetProjectParams{OrgID: o.org.ID, ID: a.ProjectID})
		if err != nil {
			return err
		}
		if in.Confirm != p.Name {
			return domain.Invalid("El nombre no coincide.")
		}
		if err := q.DeleteProject(r.Context(), db.DeleteProjectParams{OrgID: o.org.ID, ID: a.ProjectID}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActProjectDeleted, ResourceType: "project", ResourceID: a.ProjectID.String(), ProjectID: &a.ProjectID, Metadata: map[string]any{"name": p.Name}})
	})
}

// ---------------------------------------------------------------- Entornos

func (s *Server) createEnvironment(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[newEnvironment](r)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	err = s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if !a.Member {
			return domain.Conflict("not_member", "Añádete primero como miembro del proyecto.")
		}
		if err := insertEnvironment(r, q, o, a.ProjectID, *in); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActEnvCreated, ResourceType: "environment", ResourceID: in.ID.String(), ProjectID: &a.ProjectID, EnvironmentID: &in.ID, Metadata: map[string]any{"slug": in.Slug}})
	})
	return map[string]any{"id": in.ID}, err
}

func (s *Server) envTx(r *http.Request, fn func(q *db.Queries, o *orgCtx, a *domain.Access, env uuid.UUID) error) error {
	id, err := pathID(r, "envID")
	if err != nil {
		return err
	}
	return s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error { return fn(q, o, a, id) })
}

var errNeedsTwo = domain.Conflict("needs_two", "Para exigir aprobación hacen falta al menos dos personas que puedan escribir en el entorno y tengan su clave.")

var errConfirm = &domain.Error{Status: http.StatusPreconditionRequired, Code: "confirm_required", Message: "Este entorno está protegido: escribe su identificador para confirmar."}

// lockEnv comprueba el entorno y bloquea la rotación mientras dura el cambio.
func lockEnv(r *http.Request, q *db.Queries, org, project, id uuid.UUID, confirm string) (*db.Environment, error) {
	e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: org, ProjectID: project, ID: id})
	if err != nil {
		return nil, err
	}
	if e.Protected && confirm != e.Slug {
		return nil, errConfirm
	}
	return &e, nil
}

func (s *Server) updateEnvironment(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Name      string `json:"name"`
		Slug      string `json:"slug"`
		Protected bool   `json:"protected"`
		Approval  bool   `json:"require_approval"`
		Confirm   string `json:"confirm"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := validEnv(in.Name, in.Slug); err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, id uuid.UUID) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if _, err := q.LockEnvironment(r.Context(), db.LockEnvironmentParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: id}); err != nil {
			return err
		}
		e, err := lockEnv(r, q, o.org.ID, a.ProjectID, id, in.Confirm)
		if err != nil {
			return err
		}
		if in.Approval && !e.RequireApproval {
			if n, err := q.CountWriters(r.Context(), db.CountWritersParams{OrgID: o.org.ID, EnvironmentID: id}); err != nil {
				return err
			} else if n < 2 {
				return errNeedsTwo
			}
		}
		err = q.UpdateEnvironment(r.Context(), db.UpdateEnvironmentParams{Name: strings.TrimSpace(in.Name), Slug: in.Slug, Protected: in.Protected, RequireApproval: in.Approval, OrgID: o.org.ID, ID: id})
		if database.IsUnique(err) {
			return domain.Conflict("slug_taken", "Ya hay un entorno con el identificador «"+in.Slug+"».")
		} else if err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActEnvUpdated, ResourceType: "environment", ResourceID: id.String(), ProjectID: &a.ProjectID, EnvironmentID: &id,
			Metadata: map[string]any{"name": in.Name, "slug": in.Slug, "protected": in.Protected, "require_approval": in.Approval}})
	})
}

func (s *Server) deleteEnvironment(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[confirmation](r)
	if err != nil {
		return nil, err
	}
	return nil, s.envTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access, id uuid.UUID) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		e, err := q.LockEnvironment(r.Context(), db.LockEnvironmentParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: id})
		if err != nil {
			return err
		}
		if in.Confirm != e.Slug {
			return domain.Invalid("El identificador no coincide.")
		}
		if err := q.DeleteEnvironment(r.Context(), db.DeleteEnvironmentParams{OrgID: o.org.ID, ID: id}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActEnvDeleted, ResourceType: "environment", ResourceID: id.String(), ProjectID: &a.ProjectID, EnvironmentID: &id, Metadata: map[string]any{"slug": e.Slug}})
	})
}

// ---------------------------------------------------------------- Miembros

func (s *Server) listProjectMembers(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		rows, err := q.ListProjectMembers(r.Context(), db.ListProjectMembersParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		perms, err := q.ListEnvPermissions(r.Context(), db.ListEnvPermissionsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		wraps, err := q.ListWraps(r.Context(), db.ListWrapsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		for _, m := range rows {
			access := []domain.EnvGrant{}
			keys := []uuid.UUID{}
			if a.Role == domain.RoleAdmin || m.UserID == a.UserID {
				for _, p := range perms {
					if p.UserID == m.UserID {
						access = append(access, domain.EnvGrant{EnvironmentID: p.EnvironmentID, CanWrite: p.CanWrite})
					}
				}
				for _, k := range wraps {
					if k.UserID == m.UserID {
						keys = append(keys, k.EnvironmentID)
					}
				}
			}
			out = append(out, map[string]any{"user_id": m.UserID, "username": m.Username, "display_name": m.DisplayName, "role": m.Role, "created_at": m.CreatedAt,
				"enc_public_key": m.EncPublicKey, "sign_public_key": m.SignPublicKey, "identity_signature": m.IdentitySignature, "env_access": access, "keys": keys})
		}
		return nil
	})
	return out, err
}

func (s *Server) addProjectMember(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		UserID    uuid.UUID         `json:"user_id"`
		Role      string            `json:"role"`
		EnvAccess []domain.EnvGrant `json:"env_access"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := validProjectRole(in.Role); err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if _, err := q.GetOrgMember(r.Context(), db.GetOrgMemberParams{OrgID: o.org.ID, UserID: in.UserID}); err != nil {
			return err
		}
		n, err := q.AddProjectMember(r.Context(), db.AddProjectMemberParams{OrgID: o.org.ID, ProjectID: a.ProjectID, UserID: in.UserID, Role: in.Role})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.Conflict("already_member", "Esa persona ya es miembro del proyecto.")
		}
		if err := domain.SetGrants(r.Context(), q, o.org.ID, a.ProjectID, in.UserID, in.Role, in.EnvAccess); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActMemberAdded, ResourceType: "user", ResourceID: in.UserID.String(), ProjectID: &a.ProjectID, Metadata: map[string]any{"role": in.Role, "env_access": in.EnvAccess}})
	})
}

// dropKeys rota los entornos que una persona deja de poder leer. Si quien lo
// pide no aporta la rotación de alguno (porque no tiene su clave), el acceso se
// corta igualmente y el entorno queda marcado para rotar.
func (s *Server) dropKeys(r *http.Request, q *db.Queries, o *orgCtx, a *domain.Access, user uuid.UUID, lost []uuid.UUID, rotations []domain.Rotation) error {
	byEnv := map[uuid.UUID]domain.Rotation{}
	for _, x := range rotations {
		byEnv[x.EnvironmentID] = x
	}
	if len(byEnv) != len(rotations) {
		return domain.ErrStale
	}
	for _, env := range lost {
		rot, ok := byEnv[env]
		delete(byEnv, env)
		if !ok {
			if _, err := q.DeleteWrap(r.Context(), db.DeleteWrapParams{OrgID: o.org.ID, EnvironmentID: env, UserID: user}); err != nil {
				return err
			}
			if err := q.FlagRotation(r.Context(), db.FlagRotationParams{OrgID: o.org.ID, ID: env}); err != nil {
				return err
			}
			// Sin rotación siguen vivos los tokens del entorno; al menos, no los suyos.
			if _, err := q.RevokeTokensOf(r.Context(), db.RevokeTokensOfParams{OrgID: o.org.ID, UserID: user, EnvironmentID: &env}); err != nil {
				return err
			}
			continue
		}
		if err := s.rotateTx(r, q, o, a, rot, user); err != nil {
			return err
		}
	}
	if len(byEnv) != 0 {
		return domain.ErrStale
	}
	return nil
}

func (s *Server) rotateTx(r *http.Request, q *db.Queries, o *orgCtx, a *domain.Access, rot domain.Rotation, removed ...uuid.UUID) error {
	tokens, err := domain.Rotate(r.Context(), q, a, rot, removed...)
	if err != nil {
		return err
	}
	// Las propuestas abiertas iban cifradas con la clave anterior.
	changes, err := q.DropChanges(r.Context(), db.DropChangesParams{OrgID: o.org.ID, EnvironmentID: rot.EnvironmentID})
	if err != nil {
		return err
	}
	return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActKeyRotated, ResourceType: "environment", ResourceID: rot.EnvironmentID.String(), ProjectID: &a.ProjectID, EnvironmentID: &rot.EnvironmentID,
		Metadata: map[string]any{"key_version": rot.KeyVersion, "reencrypted": len(rot.Secrets), "revoked_tokens": tokens, "kept_tokens": len(rot.Tokens), "dropped_changes": changes}})
}

// heldKeys lista los entornos cuya clave conoce una persona.
func heldKeys(r *http.Request, q *db.Queries, a *domain.Access, user uuid.UUID) ([]uuid.UUID, error) {
	wraps, err := q.ListWraps(r.Context(), db.ListWrapsParams{OrgID: a.OrgID, ProjectID: a.ProjectID})
	var out []uuid.UUID
	for _, w := range wraps {
		if w.UserID == user {
			out = append(out, w.EnvironmentID)
		}
	}
	return out, err
}

func (s *Server) updateProjectMember(_ http.ResponseWriter, r *http.Request) (any, error) {
	user, err := pathID(r, "userID")
	if err != nil {
		return nil, err
	}
	in, err := decode[struct {
		Role      string            `json:"role"`
		EnvAccess []domain.EnvGrant `json:"env_access"`
		Rotations []domain.Rotation `json:"rotations"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := validProjectRole(in.Role); err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		admins, err := q.LockProjectAdmins(r.Context(), db.LockProjectAdminsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		if in.Role != domain.RoleAdmin && !others(admins, user) {
			return errLastAdmin
		}
		var lost []uuid.UUID
		if in.Role != domain.RoleAdmin {
			keep := map[uuid.UUID]bool{}
			for _, g := range in.EnvAccess {
				keep[g.EnvironmentID] = true
			}
			held, err := heldKeys(r, q, a, user)
			if err != nil {
				return err
			}
			for _, env := range held {
				if !keep[env] {
					lost = append(lost, env)
				}
			}
		}
		if user == o.p.user.ID && len(lost) > 0 {
			return domain.Conflict("self", "No puedes retirarte tu propio acceso.")
		}
		if err := s.dropKeys(r, q, o, a, user, lost, in.Rotations); err != nil {
			return err
		}
		n, err := q.SetProjectRole(r.Context(), db.SetProjectRoleParams{Role: in.Role, OrgID: o.org.ID, ProjectID: a.ProjectID, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		if err := domain.SetGrants(r.Context(), q, o.org.ID, a.ProjectID, user, in.Role, in.EnvAccess); err != nil {
			return err
		}
		if in.Role != domain.RoleAdmin {
			if _, err := q.RevokeInvitationsOf(r.Context(), db.RevokeInvitationsOfParams{OrgID: o.org.ID, ProjectID: &a.ProjectID, UserID: user}); err != nil {
				return err
			}
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActMemberUpdated, ResourceType: "user", ResourceID: user.String(), ProjectID: &a.ProjectID, Metadata: map[string]any{"role": in.Role, "env_access": in.EnvAccess, "lost_access": lost}})
	})
}

func (s *Server) revokeProjectMember(_ http.ResponseWriter, r *http.Request) (any, error) {
	user, err := pathID(r, "userID")
	if err != nil {
		return nil, err
	}
	in, err := decode[struct {
		Rotations []domain.Rotation `json:"rotations"`
	}](r)
	if err != nil {
		return nil, err
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		if user == o.p.user.ID {
			return domain.Conflict("self", "No puedes revocarte a ti mismo.")
		}
		admins, err := q.LockProjectAdmins(r.Context(), db.LockProjectAdminsParams{OrgID: o.org.ID, ProjectID: a.ProjectID})
		if err != nil {
			return err
		}
		if !others(admins, user) {
			return errLastAdmin
		}
		held, err := heldKeys(r, q, a, user)
		if err != nil {
			return err
		}
		if err := s.dropKeys(r, q, o, a, user, held, in.Rotations); err != nil {
			return err
		}
		if _, err := q.RevokeInvitationsOf(r.Context(), db.RevokeInvitationsOfParams{OrgID: o.org.ID, ProjectID: &a.ProjectID, UserID: user}); err != nil {
			return err
		}
		n, err := q.RemoveProjectMember(r.Context(), db.RemoveProjectMemberParams{OrgID: o.org.ID, ProjectID: a.ProjectID, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActMemberRevoked, ResourceType: "user", ResourceID: user.String(), ProjectID: &a.ProjectID, Metadata: map[string]any{"environments": held, "rotated": len(in.Rotations)}})
	})
}

// approveWraps entrega claves de entorno a miembros con permiso que aún no las
// tienen. Quien aprueba debe poseer esa clave.
func (s *Server) approveWraps(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Wraps []struct {
			domain.Wrap
			KeyVersion int32 `json:"key_version"`
		} `json:"wraps"`
	}](r)
	if err != nil {
		return nil, err
	}
	if len(in.Wraps) == 0 || len(in.Wraps) > 1000 {
		return nil, domain.Invalid("No hay claves que aprobar.")
	}
	return nil, s.projectTx(r, func(q *db.Queries, o *orgCtx, a *domain.Access) error {
		if err := a.RequireAdmin(); err != nil {
			return err
		}
		envs := map[uuid.UUID][]uuid.UUID{}
		for _, w := range in.Wraps {
			if _, seen := envs[w.EnvironmentID]; !seen {
				if _, err := a.RequireRead(r.Context(), q, w.EnvironmentID); err != nil {
					return err
				}
			}
			e, err := q.LockEnvironmentShared(r.Context(), db.LockEnvironmentSharedParams{OrgID: o.org.ID, ProjectID: a.ProjectID, ID: w.EnvironmentID})
			if err != nil {
				return err
			}
			if e.KeyVersion != w.KeyVersion {
				return domain.ErrStale
			}
			m, err := q.GetProjectMember(r.Context(), db.GetProjectMemberParams{OrgID: o.org.ID, ProjectID: a.ProjectID, UserID: w.UserID})
			if err != nil {
				return err
			}
			if m.Role != domain.RoleAdmin {
				if _, err := q.GetEnvPermission(r.Context(), db.GetEnvPermissionParams{OrgID: o.org.ID, EnvironmentID: w.EnvironmentID, UserID: w.UserID}); database.IsNotFound(err) {
					return domain.ErrStale
				} else if err != nil {
					return err
				}
			}
			if err := domain.StoreWrap(r.Context(), q, o.org.ID, a.ProjectID, w.KeyVersion, o.p.user.ID, w.Wrap); err != nil {
				return err
			}
			envs[w.EnvironmentID] = append(envs[w.EnvironmentID], w.UserID)
		}
		for env, users := range envs {
			if err := domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActMemberApproved, ResourceType: "environment", ResourceID: env.String(), ProjectID: &a.ProjectID, EnvironmentID: &env, Metadata: map[string]any{"users": users}}); err != nil {
				return err
			}
		}
		return nil
	})
}
