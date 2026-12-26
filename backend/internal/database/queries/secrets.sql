-- name: ListSecrets :many
SELECT s.id, s.current_version, s.created_at, s.updated_at, v.key_version, v.ciphertext, v.author_type, v.author_id, v.author_name
FROM secrets s JOIN secret_versions v ON v.secret_id = s.id AND v.version = s.current_version
WHERE s.org_id = $1 AND s.environment_id = $2 ORDER BY s.id;

-- name: CreateSecret :exec
INSERT INTO secrets (id, org_id, project_id, environment_id, current_version) VALUES ($1, $2, $3, $4, 1);

-- name: BumpSecret :execrows
UPDATE secrets SET current_version = @version, updated_at = now()
WHERE org_id = @org_id AND environment_id = @environment_id AND id = @id AND current_version = @version - 1;

-- name: InsertSecretVersion :exec
INSERT INTO secret_versions (org_id, secret_id, version, key_version, ciphertext, author_type, author_id, author_name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: DeleteSecret :execrows
DELETE FROM secrets WHERE org_id = $1 AND environment_id = $2 AND id = $3;

-- name: GetSecret :one
SELECT * FROM secrets WHERE org_id = $1 AND environment_id = $2 AND id = $3;

-- name: ListSecretVersions :many
SELECT * FROM secret_versions WHERE org_id = $1 AND secret_id = $2 ORDER BY version DESC;

-- name: ListEnvVersions :many
SELECT v.secret_id, v.version, v.key_version, v.ciphertext, s.current_version
FROM secret_versions v JOIN secrets s ON s.id = v.secret_id
WHERE v.org_id = $1 AND s.environment_id = $2 ORDER BY v.secret_id, v.version;

-- name: ReencryptVersion :execrows
UPDATE secret_versions v SET key_version = @key_version, ciphertext = @ciphertext
FROM secrets s WHERE s.id = v.secret_id AND s.environment_id = @environment_id
  AND v.org_id = @org_id AND v.secret_id = @secret_id AND v.version = @version AND v.key_version = @key_version - 1;

-- name: CountEnvVersions :one
SELECT count(*) FROM secret_versions v JOIN secrets s ON s.id = v.secret_id WHERE v.org_id = $1 AND s.environment_id = $2;

-- name: CreateToken :exec
INSERT INTO service_tokens (id, public_id, org_id, project_id, environment_id, name, can_write, auth_hash, wrapped_key, key_version, ip_allowlist, created_by, expires_at)
VALUES (@id, @public_id, @org_id, @project_id, @environment_id, @name, @can_write, @auth_hash, @wrapped_key, @key_version, @ip_allowlist, @created_by, @expires_at);

-- name: ListTokens :many
SELECT t.id, t.public_id, t.environment_id, t.name, t.can_write, t.ip_allowlist, t.created_at, t.expires_at, t.last_used_at, u.username AS created_by_name
FROM service_tokens t LEFT JOIN users u ON u.id = t.created_by
WHERE t.org_id = $1 AND t.project_id = $2 AND t.revoked_at IS NULL ORDER BY t.created_at DESC;

-- name: FindToken :one
SELECT * FROM service_tokens WHERE public_id = $1 AND revoked_at IS NULL AND expires_at > now();

-- name: TouchToken :exec
UPDATE service_tokens SET last_used_at = now() WHERE id = $1 AND org_id = $2 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: RevokeToken :execrows
UPDATE service_tokens SET revoked_at = now() WHERE org_id = $1 AND project_id = $2 AND id = $3 AND revoked_at IS NULL;

-- name: RevokeTokensOf :many
-- Quien creó un token pudo guardárselo: al perder el acceso, deja de valer.
UPDATE service_tokens SET revoked_at = now() WHERE org_id = @org_id AND created_by = @user_id::uuid AND revoked_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id))
  AND (sqlc.narg(environment_id)::uuid IS NULL OR environment_id = sqlc.narg(environment_id)) RETURNING name;

-- name: RevokeEnvTokens :many
UPDATE service_tokens SET revoked_at = now() WHERE org_id = $1 AND environment_id = $2 AND revoked_at IS NULL RETURNING name;
