-- name: CreateOrg :exec
INSERT INTO organizations (id, name) VALUES ($1, $2);

-- name: GetOrg :one
SELECT * FROM organizations WHERE id = $1;

-- name: ListMyOrgs :many
SELECT o.*, m.role FROM organizations o JOIN org_members m ON m.org_id = o.id
WHERE m.user_id = @user_id ORDER BY o.created_at;

-- name: UpdateOrg :exec
UPDATE organizations SET name = @name, require_mfa = @require_mfa, session_max_minutes = @session_max_minutes,
    ip_allowlist = @ip_allowlist WHERE id = @id;

-- name: DeleteOrg :exec
DELETE FROM organizations WHERE id = $1;

-- name: AddOrgMember :execrows
INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: GetOrgMember :one
SELECT * FROM org_members WHERE org_id = $1 AND user_id = $2;

-- name: ListOrgMembers :many
SELECT m.user_id, m.role, m.created_at, u.username, u.display_name, u.enc_public_key, u.sign_public_key, u.identity_signature,
    (u.totp_enabled_at IS NOT NULL OR EXISTS (SELECT 1 FROM webauthn_credentials c WHERE c.user_id = u.id))::boolean AS has_mfa
FROM org_members m JOIN users u ON u.id = m.user_id WHERE m.org_id = $1 ORDER BY u.username;

-- name: SetOrgRole :execrows
UPDATE org_members SET role = @role WHERE org_id = @org_id AND user_id = @user_id;

-- name: LockOrgAdmins :many
SELECT user_id FROM org_members WHERE org_id = $1 AND role = 'admin' ORDER BY user_id FOR UPDATE;

-- name: ManagesAnyProject :one
SELECT EXISTS (SELECT 1 FROM project_members WHERE org_id = $1 AND user_id = $2 AND role = 'admin')::boolean;

-- name: RemoveOrgMember :execrows
DELETE FROM org_members WHERE org_id = $1 AND user_id = $2;

-- name: FlagRotationForUser :many
-- Marca los entornos cuya clave conocía la persona, antes de retirarla.
UPDATE environments e SET rotation_required = true
FROM environment_key_wraps w WHERE w.environment_id = e.id AND w.user_id = @user_id AND e.org_id = @org_id
RETURNING e.id;

-- name: CreateInvitation :exec
INSERT INTO invitations (id, org_id, token_hash, username, org_role, project_id, project_role, env_access, invited_by, expires_at)
VALUES (@id, @org_id, @token_hash, @username, @org_role, @project_id, @project_role, @env_access, @invited_by, @expires_at);

-- name: ListInvitations :many
SELECT i.id, i.username, i.org_role, i.project_id, i.project_role, i.created_at, i.expires_at, u.username AS invited_by_name
FROM invitations i LEFT JOIN users u ON u.id = i.invited_by
WHERE i.org_id = @org_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
  AND (sqlc.narg(project_id)::uuid IS NULL OR i.project_id = sqlc.narg(project_id))
ORDER BY i.created_at DESC;

-- name: FindInvitation :one
SELECT i.* FROM invitations i WHERE i.token_hash = $1
  AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now();

-- name: AcceptInvitation :execrows
UPDATE invitations SET accepted_at = now()
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now();

-- name: RevokeInvitationsOf :execrows
-- Enlaces que repartió, o que recibió, alguien que pierde el acceso.
UPDATE invitations SET revoked_at = now() WHERE org_id = @org_id AND accepted_at IS NULL AND revoked_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id))
  AND (invited_by = @user_id::uuid OR (@received::boolean AND username = (SELECT u.username FROM users u WHERE u.id = @user_id::uuid)));

-- name: RevokeInvitation :execrows
UPDATE invitations SET revoked_at = now() WHERE id = @id AND org_id = @org_id AND accepted_at IS NULL AND revoked_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id));
