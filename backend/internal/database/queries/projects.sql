-- name: CreateProject :exec
INSERT INTO projects (id, org_id, name, description, created_by) VALUES (@id, @org_id, @name, @description, @created_by);

-- name: ListProjects :many
-- Los administradores de la organización ven todos; el resto, solo los suyos, y
-- los recuentos no delatan entornos a los que no llegan.
SELECT p.id, p.name, p.description, p.created_at, p.updated_at, pm.role,
    (SELECT count(*) FROM environments e WHERE e.project_id = p.id AND (@all_projects::boolean OR pm.role = 'admin'
        OR EXISTS (SELECT 1 FROM environment_permissions ep WHERE ep.environment_id = e.id AND ep.user_id = @user_id))) AS environments,
    (SELECT count(*) FROM secrets s WHERE s.project_id = p.id AND s.deleted_at IS NULL AND (@all_projects::boolean OR pm.role = 'admin'
        OR EXISTS (SELECT 1 FROM environment_permissions ep WHERE ep.environment_id = s.environment_id AND ep.user_id = @user_id))) AS secrets,
    (SELECT count(*) FROM project_members x WHERE x.project_id = p.id) AS members,
    (SELECT count(*) FROM environments e JOIN project_members x ON x.project_id = e.project_id
        LEFT JOIN environment_permissions ep ON ep.environment_id = e.id AND ep.user_id = x.user_id
        LEFT JOIN environment_key_wraps w ON w.environment_id = e.id AND w.user_id = x.user_id
        WHERE e.project_id = p.id AND (x.role = 'admin' OR ep.user_id IS NOT NULL) AND w.user_id IS NULL) AS pending_keys,
    (SELECT count(*) FROM environments e WHERE e.project_id = p.id AND e.rotation_required) AS rotations,
    (SELECT count(*) FROM change_requests c WHERE c.project_id = p.id AND c.proposed_by <> @user_id AND (@all_projects::boolean OR pm.role = 'admin'
        OR (pm.role = 'developer' AND EXISTS (SELECT 1 FROM environment_permissions ep WHERE ep.environment_id = c.environment_id AND ep.user_id = @user_id AND ep.can_write)))) AS changes
FROM projects p LEFT JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = @user_id
WHERE p.org_id = @org_id AND (pm.user_id IS NOT NULL OR @all_projects::boolean)
ORDER BY p.updated_at DESC;

-- name: GetProject :one
SELECT * FROM projects WHERE org_id = $1 AND id = $2;

-- name: UpdateProject :exec
UPDATE projects SET name = @name, description = @description, updated_at = now() WHERE org_id = @org_id AND id = @id;

-- name: TouchProject :exec
UPDATE projects SET updated_at = now() WHERE org_id = $1 AND id = $2;

-- name: DeleteProject :exec
DELETE FROM projects WHERE org_id = $1 AND id = $2;

-- name: CreateEnvironment :exec
INSERT INTO environments (id, org_id, project_id, name, slug, protected, require_approval, position)
VALUES (@id, @org_id, @project_id, @name, @slug, @protected, @require_approval,
    (SELECT coalesce(max(x.position), 0) + 1 FROM environments x WHERE x.project_id = @project_id));

-- name: ListEnvironments :many
SELECT e.*, (SELECT count(*) FROM secrets s WHERE s.environment_id = e.id AND s.deleted_at IS NULL) AS secrets,
    (SELECT count(*) FROM change_requests c WHERE c.environment_id = e.id) AS changes
FROM environments e WHERE e.org_id = $1 AND e.project_id = $2 ORDER BY e.position;

-- name: GetEnvironment :one
SELECT * FROM environments WHERE org_id = $1 AND project_id = $2 AND id = $3;

-- name: LockEnvironmentShared :one
SELECT * FROM environments WHERE org_id = $1 AND project_id = $2 AND id = $3 FOR SHARE;

-- name: LockEnvironment :one
SELECT * FROM environments WHERE org_id = $1 AND project_id = $2 AND id = $3 FOR UPDATE;

-- name: UpdateEnvironment :exec
UPDATE environments SET name = @name, slug = @slug, protected = @protected, require_approval = @require_approval WHERE org_id = @org_id AND id = @id;

-- name: DeleteEnvironment :exec
DELETE FROM environments WHERE org_id = $1 AND id = $2;

-- name: SetKeyVersion :exec
UPDATE environments SET key_version = @key_version, rotation_required = false WHERE org_id = @org_id AND id = @id;

-- name: FlagRotation :exec
UPDATE environments SET rotation_required = true WHERE org_id = $1 AND id = $2;

-- name: AddProjectMember :execrows
INSERT INTO project_members (org_id, project_id, user_id, role) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING;

-- name: GetProjectMember :one
SELECT * FROM project_members WHERE org_id = $1 AND project_id = $2 AND user_id = $3;

-- name: ListProjectMembers :many
SELECT pm.user_id, pm.role, pm.created_at, u.username, u.display_name, u.enc_public_key, u.sign_public_key, u.identity_signature
FROM project_members pm JOIN users u ON u.id = pm.user_id
WHERE pm.org_id = $1 AND pm.project_id = $2 ORDER BY u.username;

-- name: LockProjectAdmins :many
SELECT user_id FROM project_members WHERE org_id = $1 AND project_id = $2 AND role = 'admin' ORDER BY user_id FOR UPDATE;

-- name: SetProjectRole :execrows
UPDATE project_members SET role = @role WHERE org_id = @org_id AND project_id = @project_id AND user_id = @user_id;

-- name: RemoveProjectMember :execrows
DELETE FROM project_members WHERE org_id = $1 AND project_id = $2 AND user_id = $3;

-- name: SetEnvPermission :exec
INSERT INTO environment_permissions (org_id, project_id, environment_id, user_id, can_write)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (environment_id, user_id) DO UPDATE SET can_write = EXCLUDED.can_write;

-- name: DeleteEnvPermissions :exec
DELETE FROM environment_permissions WHERE org_id = $1 AND project_id = $2 AND user_id = $3;

-- name: ListEnvPermissions :many
SELECT * FROM environment_permissions WHERE org_id = $1 AND project_id = $2;

-- name: GetEnvPermission :one
SELECT * FROM environment_permissions WHERE org_id = $1 AND environment_id = $2 AND user_id = $3;

-- name: InsertWrap :exec
INSERT INTO environment_key_wraps (org_id, project_id, environment_id, user_id, key_version, ephemeral_key, ciphertext, wrapped_by, signature)
VALUES (@org_id, @project_id, @environment_id, @user_id, @key_version, @ephemeral_key, @ciphertext, @wrapped_by, @signature)
ON CONFLICT (environment_id, user_id) DO NOTHING;

-- name: DeleteWraps :exec
DELETE FROM environment_key_wraps WHERE org_id = $1 AND environment_id = $2;

-- name: DeleteWrap :execrows
DELETE FROM environment_key_wraps WHERE org_id = $1 AND environment_id = $2 AND user_id = $3;

-- name: GetWrap :one
SELECT * FROM environment_key_wraps WHERE org_id = $1 AND environment_id = $2 AND user_id = $3;

-- name: ListWraps :many
SELECT environment_id, user_id, key_version, wrapped_by, created_at FROM environment_key_wraps WHERE org_id = $1 AND project_id = $2
ORDER BY environment_id; -- orden fijo: dos rotaciones a la vez no se bloquean entre sí

-- name: ListEnvWrapUsers :many
SELECT user_id FROM environment_key_wraps WHERE org_id = $1 AND environment_id = $2;

-- name: GetSigner :one
SELECT id, username, enc_public_key, sign_public_key FROM users WHERE id = $1;
