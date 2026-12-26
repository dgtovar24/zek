package domain

import (
	"context"

	"github.com/google/uuid"

	"github.com/dgtovar24/zek/backend/internal/database"
	"github.com/dgtovar24/zek/backend/internal/database/db"
)

// Roles de proyecto y de organización.
const (
	RoleAdmin     = "admin"
	RoleDeveloper = "developer"
	RoleViewer    = "viewer"
	RoleMember    = "member" // de organización, sin privilegios
)

// Access es el acceso efectivo de una persona a un proyecto.
type Access struct {
	OrgID     uuid.UUID
	ProjectID uuid.UUID
	UserID    uuid.UUID
	Role      string
	Member    bool // figura como miembro, no solo como admin de la organización
}

// ProjectAccess resuelve el rol efectivo. Quien administra la organización
// gestiona todos los proyectos, pero sin clave envuelta no descifra nada.
func ProjectAccess(ctx context.Context, q *db.Queries, org, project, user uuid.UUID, orgRole string) (*Access, error) {
	if _, err := q.GetProject(ctx, db.GetProjectParams{OrgID: org, ID: project}); err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a := &Access{OrgID: org, ProjectID: project, UserID: user}
	m, err := q.GetProjectMember(ctx, db.GetProjectMemberParams{OrgID: org, ProjectID: project, UserID: user})
	switch {
	case err == nil:
		a.Role, a.Member = m.Role, true
	case !database.IsNotFound(err):
		return nil, err
	}
	if orgRole == RoleAdmin {
		a.Role = RoleAdmin
	}
	if a.Role == "" {
		return nil, ErrNotFound // sin revelar que el proyecto existe
	}
	return a, nil
}

// RequireAdmin exige administrar el proyecto.
func (a *Access) RequireAdmin() error {
	if a.Role != RoleAdmin {
		return ErrForbidden
	}
	return nil
}

// env devuelve si puede leer el entorno y si puede modificarlo.
func (a *Access) env(ctx context.Context, q *db.Queries, env uuid.UUID) (read, write bool, err error) {
	if a.Role == RoleAdmin {
		return true, true, nil
	}
	p, err := q.GetEnvPermission(ctx, db.GetEnvPermissionParams{OrgID: a.OrgID, EnvironmentID: env, UserID: a.UserID})
	if database.IsNotFound(err) {
		return false, false, nil
	} else if err != nil {
		return false, false, err
	}
	return true, p.CanWrite && a.Role == RoleDeveloper, nil
}

// RequireRead exige permiso de lectura y una clave envuelta vigente.
func (a *Access) RequireRead(ctx context.Context, q *db.Queries, env uuid.UUID) (*db.EnvironmentKeyWrap, error) {
	read, _, err := a.env(ctx, q, env)
	if err != nil {
		return nil, err
	}
	if !read {
		return nil, ErrNotFound
	}
	w, err := q.GetWrap(ctx, db.GetWrapParams{OrgID: a.OrgID, EnvironmentID: env, UserID: a.UserID})
	if database.IsNotFound(err) {
		return nil, ErrKeyPending
	}
	return &w, err
}

// RequireWrite exige permiso de escritura y una clave envuelta vigente.
func (a *Access) RequireWrite(ctx context.Context, q *db.Queries, env uuid.UUID) error {
	if _, err := a.RequireRead(ctx, q, env); err != nil {
		return err
	}
	_, write, err := a.env(ctx, q, env)
	if err == nil && !write {
		err = ErrForbidden
	}
	return err
}

// EnvGrant es el permiso de una persona sobre un entorno.
type EnvGrant struct {
	EnvironmentID uuid.UUID `json:"environment_id"`
	CanWrite      bool      `json:"can_write"`
}

// SetGrants sustituye los permisos por entorno de un miembro. Los entornos que
// ya no existen se ignoran (una invitación puede ser anterior a su borrado).
func SetGrants(ctx context.Context, q *db.Queries, org, project, user uuid.UUID, role string, grants []EnvGrant) error {
	if err := q.DeleteEnvPermissions(ctx, db.DeleteEnvPermissionsParams{OrgID: org, ProjectID: project, UserID: user}); err != nil {
		return err
	}
	if role == RoleAdmin {
		return nil // su acceso cubre todos los entornos, presentes y futuros
	}
	for _, g := range grants {
		if _, err := q.GetEnvironment(ctx, db.GetEnvironmentParams{OrgID: org, ProjectID: project, ID: g.EnvironmentID}); database.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if err := q.SetEnvPermission(ctx, db.SetEnvPermissionParams{
			OrgID: org, ProjectID: project, EnvironmentID: g.EnvironmentID, UserID: user, CanWrite: g.CanWrite && role == RoleDeveloper,
		}); err != nil {
			return err
		}
	}
	return nil
}
