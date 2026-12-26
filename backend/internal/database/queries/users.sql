-- name: SetContext :exec
SELECT set_config('app.current_org_id', sqlc.arg(org_id)::text, true),
       set_config('app.current_user_id', sqlc.arg(user_id)::text, true),
       set_config('app.lookup_key', sqlc.arg(lookup_key)::text, true);

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: LockBootstrap :exec
SELECT pg_advisory_xact_lock(7305111);

-- name: CreateUser :exec
INSERT INTO users (id, username, display_name, client_salt, kdf_memory_kib, kdf_iterations, kdf_parallelism,
    auth_hash, enc_public_key, sign_public_key, identity_signature, wrapped_keys, recovery_keys, is_instance_admin, last_org_id)
VALUES (@id, @username, @display_name, @client_salt, @kdf_memory_kib, @kdf_iterations, @kdf_parallelism,
    @auth_hash, @enc_public_key, @sign_public_key, @identity_signature, @wrapped_keys, @recovery_keys, @is_instance_admin, @last_org_id);

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = $1;

-- name: UpdateProfile :exec
UPDATE users SET display_name = @display_name, auto_lock_minutes = @auto_lock_minutes,
    clipboard_seconds = @clipboard_seconds, updated_at = now() WHERE id = @id;

-- name: SetLastOrg :exec
UPDATE users SET last_org_id = @org_id WHERE id = @id;

-- name: UpdateCredentials :exec
UPDATE users SET client_salt = @client_salt, kdf_memory_kib = @kdf_memory_kib, kdf_iterations = @kdf_iterations,
    kdf_parallelism = @kdf_parallelism, auth_hash = @auth_hash, wrapped_keys = @wrapped_keys, updated_at = now()
WHERE id = @id;

-- name: UpdateRecovery :exec
UPDATE users SET recovery_keys = @recovery_keys, recovery_created_at = now(), updated_at = now() WHERE id = @id;

-- name: SetTOTPSecret :exec
UPDATE users SET totp_secret = @totp_secret, totp_enabled_at = NULL WHERE id = @id;

-- name: EnableTOTP :exec
UPDATE users SET totp_enabled_at = now() WHERE id = $1;

-- name: ClearTOTP :exec
UPDATE users SET totp_secret = NULL, totp_enabled_at = NULL WHERE id = $1;

-- name: DeleteBackupCodes :exec
DELETE FROM totp_backup_codes WHERE user_id = $1;

-- name: AddBackupCode :exec
INSERT INTO totp_backup_codes (user_id, code_hash) VALUES ($1, $2);

-- name: UseBackupCode :execrows
DELETE FROM totp_backup_codes WHERE user_id = $1 AND code_hash = $2;

-- name: CountBackupCodes :one
SELECT count(*) FROM totp_backup_codes WHERE user_id = $1;

-- name: ListCredentials :many
SELECT * FROM webauthn_credentials WHERE user_id = $1 ORDER BY created_at;

-- name: CreateCredential :exec
INSERT INTO webauthn_credentials (id, user_id, credential_id, name, credential, prf_keys)
VALUES (@id, @user_id, @credential_id, @name, @credential, @prf_keys);

-- name: SetCredentialKeys :execrows
UPDATE webauthn_credentials SET prf_keys = @prf_keys WHERE id = @id AND user_id = @user_id;

-- name: TouchCredential :exec
UPDATE webauthn_credentials SET credential = @credential, last_used_at = now() WHERE credential_id = @credential_id;

-- name: DeleteCredential :execrows
DELETE FROM webauthn_credentials WHERE id = $1 AND user_id = $2;

-- name: DeleteAllCredentials :exec
DELETE FROM webauthn_credentials WHERE user_id = $1;

-- name: ListPins :many
SELECT * FROM identity_pins WHERE owner_id = $1;

-- name: UpsertPin :execrows
-- Una huella ya fijada solo puede pasar a verificada; nunca cambiar de clave.
INSERT INTO identity_pins (owner_id, subject_id, public_keys, verified, signature)
VALUES (@owner_id, @subject_id, @public_keys, @verified, @signature)
ON CONFLICT (owner_id, subject_id) DO UPDATE SET verified = EXCLUDED.verified, signature = EXCLUDED.signature
WHERE identity_pins.public_keys = EXCLUDED.public_keys;
