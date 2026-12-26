package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/auth"
	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
	"github.com/dgtovar24/zek/backend/internal/domain"
)

func (o *orgCtx) requireAdmin() error {
	if o.role != domain.RoleAdmin {
		return domain.ErrForbidden
	}
	return nil
}

func (s *Server) createOrg(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Name string `json:"name"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 128); err != nil {
		return nil, err
	}
	u := &principalFrom(r).user
	if !u.IsInstanceAdmin {
		return nil, domain.ErrForbidden
	}
	id := uuid.Must(uuid.NewV7())
	err = s.store.Tx(r.Context(), database.Scope{OrgID: id, UserID: u.ID}, func(q *db.Queries) error {
		if err := q.CreateOrg(r.Context(), db.CreateOrgParams{ID: id, Name: strings.TrimSpace(in.Name)}); err != nil {
			return err
		}
		if _, err := q.AddOrgMember(r.Context(), db.AddOrgMemberParams{OrgID: id, UserID: u.ID, Role: domain.RoleAdmin}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, id, s.actor(r), domain.Event{Action: domain.ActOrgCreated, ResourceType: "organization", ResourceID: id.String()})
	})
	return map[string]any{"id": id}, err
}

func (s *Server) getOrg(_ http.ResponseWriter, r *http.Request) (any, error) {
	o := orgFrom(r)
	return map[string]any{"id": o.org.ID, "name": o.org.Name, "role": o.role, "require_mfa": o.org.RequireMfa,
		"session_max_minutes": o.org.SessionMaxMinutes, "ip_allowlist": o.org.IpAllowlist, "created_at": o.org.CreatedAt, "your_ip": ipFrom(r)}, nil
}

func (s *Server) updateOrg(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Name              string   `json:"name"`
		RequireMFA        bool     `json:"require_mfa"`
		SessionMaxMinutes int32    `json:"session_max_minutes"`
		IPAllowlist       []string `json:"ip_allowlist"`
	}](r)
	if err != nil {
		return nil, err
	}
	if err := text("Nombre", in.Name, 1, 128); err != nil {
		return nil, err
	}
	if in.SessionMaxMinutes < 15 || in.SessionMaxMinutes > 43200 {
		return nil, domain.Invalid("La duración de sesión debe estar entre 15 minutos y 30 días.")
	}
	cidrs, err := parseCIDRs(in.IPAllowlist)
	if err != nil {
		return nil, err
	}
	// Evita que quien cambia la política se quede fuera.
	if !ipAllowed(ipFrom(r), cidrs) {
		return nil, domain.Conflict("self_lockout", "La lista no incluye tu IP actual ("+ipFrom(r)+") y perderías el acceso.")
	}
	if in.RequireMFA && !principalFrom(r).session.MFA {
		return nil, domain.Conflict("self_lockout", "Activa primero la verificación en dos pasos en tu cuenta.")
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := o.requireAdmin(); err != nil {
			return err
		}
		if err := q.UpdateOrg(r.Context(), db.UpdateOrgParams{Name: strings.TrimSpace(in.Name), RequireMfa: in.RequireMFA, SessionMaxMinutes: in.SessionMaxMinutes, IpAllowlist: cidrs, ID: o.org.ID}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActOrgUpdated, ResourceType: "organization", ResourceID: o.org.ID.String(),
			Metadata: map[string]any{"name": in.Name, "require_mfa": in.RequireMFA, "session_max_minutes": in.SessionMaxMinutes, "ip_allowlist": cidrs}})
	})
}

func (s *Server) deleteOrg(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Confirm    string `json:"confirm"`
		AuthSecret []byte `json:"auth_secret"`
	}](r)
	if err != nil {
		return nil, err
	}
	o := orgFrom(r)
	if err := o.requireAdmin(); err != nil {
		return nil, err
	}
	if in.Confirm != o.org.Name {
		return nil, domain.Invalid("El nombre no coincide.")
	}
	if err := s.reauth(r, in.AuthSecret); err != nil {
		return nil, err
	}
	s.log.WarnContext(r.Context(), "organización eliminada", "org_id", o.org.ID, "user_id", o.p.user.ID)
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := q.DeleteOrg(r.Context(), o.org.ID); err != nil {
			return err
		}
		// La auditoría no se borra con la organización.
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActOrgDeleted, ResourceType: "organization", ResourceID: o.org.ID.String(), Metadata: map[string]any{"name": o.org.Name}})
	})
}

func (s *Server) listOrgMembers(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []map[string]any{}
	err := s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		// Quien administra algún proyecto necesita la lista para añadir gente.
		if manages, err := q.ManagesAnyProject(r.Context(), db.ManagesAnyProjectParams{OrgID: o.org.ID, UserID: o.p.user.ID}); err != nil {
			return err
		} else if !manages && o.role != domain.RoleAdmin {
			return domain.ErrForbidden
		}
		rows, err := q.ListOrgMembers(r.Context(), o.org.ID)
		for _, m := range rows {
			e := map[string]any{"user_id": m.UserID, "username": m.Username, "display_name": m.DisplayName, "role": m.Role, "created_at": m.CreatedAt,
				"enc_public_key": m.EncPublicKey, "sign_public_key": m.SignPublicKey, "identity_signature": m.IdentitySignature}
			if o.role == domain.RoleAdmin {
				e["has_mfa"] = m.HasMfa
			}
			out = append(out, e)
		}
		return err
	})
	return out, err
}

var errLastAdmin = domain.Conflict("last_admin", "Tiene que quedar al menos un administrador.")

func others(ids []uuid.UUID, user uuid.UUID) bool {
	for _, id := range ids {
		if id != user {
			return true
		}
	}
	return false
}

func (s *Server) setOrgRole(_ http.ResponseWriter, r *http.Request) (any, error) {
	user, err := pathID(r, "userID")
	if err != nil {
		return nil, err
	}
	in, err := decode[struct {
		Role string `json:"role"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Role != domain.RoleAdmin && in.Role != domain.RoleMember {
		return nil, domain.Invalid("Rol no válido.")
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := o.requireAdmin(); err != nil {
			return err
		}
		admins, err := q.LockOrgAdmins(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		if in.Role != domain.RoleAdmin && !others(admins, user) {
			return errLastAdmin
		}
		n, err := q.SetOrgRole(r.Context(), db.SetOrgRoleParams{Role: in.Role, OrgID: o.org.ID, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		if in.Role != domain.RoleAdmin {
			if _, err := q.RevokeInvitationsOf(r.Context(), db.RevokeInvitationsOfParams{OrgID: o.org.ID, UserID: user}); err != nil {
				return err
			}
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActOrgMemberRole, ResourceType: "user", ResourceID: user.String(), Metadata: map[string]any{"role": in.Role}})
	})
}

func (s *Server) removeOrgMember(_ http.ResponseWriter, r *http.Request) (any, error) {
	user, err := pathID(r, "userID")
	if err != nil {
		return nil, err
	}
	var envs []uuid.UUID
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := o.requireAdmin(); err != nil {
			return err
		}
		if user == o.p.user.ID {
			return domain.Conflict("self", "No puedes expulsarte a ti mismo.")
		}
		admins, err := q.LockOrgAdmins(r.Context(), o.org.ID)
		if err != nil {
			return err
		}
		if !others(admins, user) {
			return errLastAdmin
		}
		// El acceso se corta ya; los entornos quedan marcados hasta que alguien
		// con la clave los rote desde su navegador.
		if envs, err = q.FlagRotationForUser(r.Context(), db.FlagRotationForUserParams{UserID: user, OrgID: o.org.ID}); err != nil {
			return err
		}
		tokens, err := q.RevokeTokensOf(r.Context(), db.RevokeTokensOfParams{OrgID: o.org.ID, UserID: user})
		if err != nil {
			return err
		}
		if _, err := q.RevokeInvitationsOf(r.Context(), db.RevokeInvitationsOfParams{OrgID: o.org.ID, UserID: user, Received: true}); err != nil {
			return err
		}
		n, err := q.RemoveOrgMember(r.Context(), db.RemoveOrgMemberParams{OrgID: o.org.ID, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActOrgMemberRemoved, ResourceType: "user", ResourceID: user.String(), Metadata: map[string]any{"rotation_required": envs, "revoked_tokens": tokens}})
	})
	return map[string]any{"rotation_required": envs}, err
}

// ------------------------------------------------------------ Invitaciones

func (s *Server) listInvitations(_ http.ResponseWriter, r *http.Request) (any, error) {
	var project *uuid.UUID
	if v := r.URL.Query().Get("project_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, domain.ErrNotFound
		}
		project = &id
	}
	out := []map[string]any{}
	err := s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := inviteAccess(r, q, o, project); err != nil {
			return err
		}
		rows, err := q.ListInvitations(r.Context(), db.ListInvitationsParams{OrgID: o.org.ID, ProjectID: project})
		for _, i := range rows {
			out = append(out, map[string]any{"id": i.ID, "username": i.Username, "org_role": i.OrgRole, "project_id": i.ProjectID, "project_role": i.ProjectRole,
				"created_at": i.CreatedAt, "expires_at": i.ExpiresAt, "invited_by": i.InvitedByName})
		}
		return err
	})
	return out, err
}

// inviteAccess: administrar la organización, o el proyecto concreto.
func inviteAccess(r *http.Request, q *db.Queries, o *orgCtx, project *uuid.UUID) error {
	if project == nil {
		return o.requireAdmin()
	}
	a, err := domain.ProjectAccess(r.Context(), q, o.org.ID, *project, o.p.user.ID, o.role)
	if err != nil {
		return err
	}
	return a.RequireAdmin()
}

func validProjectRole(role string) error {
	if role != domain.RoleAdmin && role != domain.RoleDeveloper && role != domain.RoleViewer {
		return domain.Invalid("Rol no válido.")
	}
	return nil
}

func (s *Server) createInvitation(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := decode[struct {
		Username    string            `json:"username"`
		OrgRole     string            `json:"org_role"`
		ProjectID   *uuid.UUID        `json:"project_id"`
		ProjectRole *string           `json:"project_role"`
		EnvAccess   []domain.EnvGrant `json:"env_access"`
		ExpiresIn   int               `json:"expires_in_hours"`
	}](r)
	if err != nil {
		return nil, err
	}
	name, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	if in.OrgRole != domain.RoleAdmin && in.OrgRole != domain.RoleMember {
		return nil, domain.Invalid("Rol no válido.")
	}
	if (in.ProjectID == nil) != (in.ProjectRole == nil) {
		return nil, domain.Invalid("Indica el proyecto y el rol juntos.")
	}
	if in.ProjectRole != nil {
		if err := validProjectRole(*in.ProjectRole); err != nil {
			return nil, err
		}
	}
	if in.ExpiresIn < 1 || in.ExpiresIn > 168 {
		return nil, domain.Invalid("La invitación debe caducar entre 1 hora y 7 días.")
	}
	if in.EnvAccess == nil {
		in.EnvAccess = []domain.EnvGrant{}
	}
	access, err := json.Marshal(in.EnvAccess)
	if err != nil {
		return nil, err
	}
	token, id := auth.RandomToken(), uuid.Must(uuid.NewV7())
	expires := time.Now().Add(time.Duration(in.ExpiresIn) * time.Hour).UTC()
	err = s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := inviteAccess(r, q, o, in.ProjectID); err != nil {
			return err
		}
		if in.OrgRole == domain.RoleAdmin {
			if err := o.requireAdmin(); err != nil {
				return err
			}
		}
		if u, err := q.GetUserByUsername(r.Context(), name); err == nil {
			if _, err := q.GetOrgMember(r.Context(), db.GetOrgMemberParams{OrgID: o.org.ID, UserID: u.ID}); err == nil {
				return domain.Conflict("already_member", "Esa persona ya está en la organización. Añádela directamente al proyecto.")
			} else if !database.IsNotFound(err) {
				return err
			}
		} else if !database.IsNotFound(err) {
			return err
		}
		if err := q.CreateInvitation(r.Context(), db.CreateInvitationParams{ID: id, OrgID: o.org.ID, TokenHash: auth.HashToken(token), Username: name, OrgRole: in.OrgRole,
			ProjectID: in.ProjectID, ProjectRole: in.ProjectRole, EnvAccess: access, InvitedBy: &o.p.user.ID, ExpiresAt: expires}); err != nil {
			return err
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActInviteCreated, ResourceType: "invitation", ResourceID: id.String(), ProjectID: in.ProjectID,
			Metadata: map[string]any{"username": name, "org_role": in.OrgRole, "project_role": in.ProjectRole, "env_access": in.EnvAccess}})
	})
	return map[string]any{"id": id, "token": token, "expires_at": expires}, err
}

func (s *Server) revokeInvitation(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r, "invitationID")
	if err != nil {
		return nil, err
	}
	var project *uuid.UUID
	if v := r.URL.Query().Get("project_id"); v != "" {
		p, err := uuid.Parse(v)
		if err != nil {
			return nil, domain.ErrNotFound
		}
		project = &p
	}
	return nil, s.orgTx(r, func(q *db.Queries, o *orgCtx) error {
		if err := inviteAccess(r, q, o, project); err != nil {
			return err
		}
		n, err := q.RevokeInvitation(r.Context(), db.RevokeInvitationParams{ID: id, OrgID: o.org.ID, ProjectID: project})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return domain.Record(r.Context(), q, o.org.ID, s.actor(r), domain.Event{Action: domain.ActInviteRevoked, ResourceType: "invitation", ResourceID: id.String(), ProjectID: project})
	})
}
