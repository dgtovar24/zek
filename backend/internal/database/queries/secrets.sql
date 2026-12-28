-- name: ListSecrets :many
SELECT s.id, s.current_version, s.created_at, s.updated_at, v.key_version, v.ciphertext, v.author_type, v.author_id, v.author_name
FROM secrets s JOIN secret_versions v ON v.secret_id = s.id AND v.version = s.current_version
WHERE s.org_id = $1 AND s.environment_id = $2 AND s.deleted_at IS NULL ORDER BY s.id;

-- name: CreateSecret :exec
INSERT INTO secrets (id, org_id, project_id, environment_id, current_version) VALUES ($1, $2, $3, $4, 1);

-- name: BumpSecret :execrows
UPDATE secrets SET current_version = @version, updated_at = now()
WHERE org_id = @org_id AND environment_id = @environment_id AND id = @id AND current_version = @version - 1 AND deleted_at IS NULL;

-- name: InsertSecretVersion :exec
INSERT INTO secret_versions (org_id, secret_id, version, key_version, ciphertext, author_type, author_id, author_name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: TrashSecret :execrows
UPDATE secrets SET deleted_at = now(), deleted_by_name = @deleted_by_name::text
WHERE org_id = @org_id AND environment_id = @environment_id AND id = @id AND deleted_at IS NULL;

-- name: RestoreSecret :execrows
UPDATE secrets SET deleted_at = NULL, deleted_by_name = NULL, updated_at = now()
WHERE org_id = $1 AND environment_id = $2 AND id = $3 AND deleted_at IS NOT NULL;

-- name: ListTrash :many
SELECT s.id, s.current_version, s.deleted_at, s.deleted_by_name, v.ciphertext
FROM secrets s JOIN secret_versions v ON v.secret_id = s.id AND v.version = s.current_version
WHERE s.org_id = $1 AND s.environment_id = $2 AND s.deleted_at IS NOT NULL ORDER BY s.deleted_at DESC, s.id;

-- name: PurgeSecrets :many
-- Solo se vacía lo que ya está en la papelera.
DELETE FROM secrets WHERE org_id = @org_id AND environment_id = @environment_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NOT NULL RETURNING id;

-- name: ExpiredTrashOrgs :many
SELECT expired_trash(@before::timestamptz)::uuid;

-- name: PurgeExpired :many
DELETE FROM secrets WHERE org_id = @org_id AND deleted_at < @before::timestamptz RETURNING id, project_id, environment_id;

-- name: GetSecret :one
SELECT * FROM secrets WHERE org_id = $1 AND environment_id = $2 AND id = $3 AND deleted_at IS NULL;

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
INSERT INTO service_tokens (id, public_id, org_id, project_id, environment_id, name, can_write, auth_hash, wrapped_key, key_version, enc_public_key, key_signature, ip_allowlist, created_by, expires_at)
VALUES (@id, @public_id, @org_id, @project_id, @environment_id, @name, @can_write, @auth_hash, @wrapped_key, @key_version, @enc_public_key, @key_signature, @ip_allowlist, @created_by, @expires_at);

-- name: ListTokens :many
SELECT t.id, t.public_id, t.environment_id, t.name, t.can_write, t.ip_allowlist, t.created_at, t.expires_at, t.last_used_at, (t.enc_public_key IS NOT NULL)::boolean AS survives_rotation, u.username AS created_by_name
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

-- name: ListRotatableTokens :many
-- Los tokens vivos de un entorno, con la identidad de quien firmó su clave.
SELECT t.id, t.public_id, t.name, t.enc_public_key, t.key_signature, t.created_by, u.username, u.enc_public_key AS creator_enc_key, u.sign_public_key AS creator_sign_key
FROM service_tokens t LEFT JOIN users u ON u.id = t.created_by
WHERE t.org_id = $1 AND t.environment_id = $2 AND t.revoked_at IS NULL AND t.expires_at > now() ORDER BY t.id;

-- name: RevokeTokens :many
UPDATE service_tokens SET revoked_at = now() WHERE org_id = @org_id AND environment_id = @environment_id AND id = ANY(@ids::uuid[]) AND revoked_at IS NULL RETURNING name;

-- name: AddTokenLink :exec
INSERT INTO service_token_links (org_id, token_id, key_version, ephemeral_key, ciphertext) VALUES ($1, $2, $3, $4, $5);

-- name: ListTokenLinks :many
SELECT key_version, ephemeral_key, ciphertext FROM service_token_links WHERE org_id = $1 AND token_id = $2 ORDER BY key_version;

-- name: GetPersonal :one
SELECT * FROM personal_values WHERE org_id = $1 AND environment_id = $2 AND user_id = $3;

-- name: CreatePersonal :execrows
INSERT INTO personal_values (org_id, project_id, environment_id, user_id, version, ephemeral_key, ciphertext, signature)
VALUES (@org_id, @project_id, @environment_id, @user_id, 1, @ephemeral_key, @ciphertext, @signature) ON CONFLICT DO NOTHING;

-- name: UpdatePersonal :execrows
UPDATE personal_values SET version = @version, ephemeral_key = @ephemeral_key, ciphertext = @ciphertext, signature = @signature, updated_at = now()
WHERE org_id = @org_id AND environment_id = @environment_id AND user_id = @user_id AND version = @version - 1;

-- name: CreateChange :exec
INSERT INTO change_requests (id, org_id, project_id, environment_id, key_version, note, batch, proposed_by, proposed_name)
VALUES (@id, @org_id, @project_id, @environment_id, @key_version, @note, @batch, @proposed_by, @proposed_name);

-- name: ListChanges :many
SELECT * FROM change_requests WHERE org_id = $1 AND environment_id = $2 ORDER BY created_at;

-- name: LockChange :one
SELECT * FROM change_requests WHERE org_id = $1 AND environment_id = $2 AND id = $3 FOR UPDATE;

-- name: DeleteChange :exec
DELETE FROM change_requests WHERE org_id = $1 AND id = $2;

-- name: DropChanges :many
DELETE FROM change_requests WHERE org_id = $1 AND environment_id = $2 RETURNING id;

-- name: CountWriters :one
-- Personas que pueden escribir en el entorno y tienen su clave.
SELECT count(*) FROM environment_key_wraps w
JOIN project_members m ON m.project_id = w.project_id AND m.user_id = w.user_id
JOIN org_members o ON o.org_id = w.org_id AND o.user_id = w.user_id
LEFT JOIN environment_permissions p ON p.environment_id = w.environment_id AND p.user_id = w.user_id
WHERE w.org_id = $1 AND w.environment_id = $2 AND (m.role = 'admin' OR o.role = 'admin' OR (m.role = 'developer' AND p.can_write));
