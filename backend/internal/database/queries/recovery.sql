-- name: GetRecovery :one
SELECT * FROM org_recovery WHERE org_id = $1;

-- name: CreateRecovery :exec
INSERT INTO org_recovery (org_id, id, public_key, threshold, shares, created_by, signature)
VALUES (@org_id, @id, @public_key, @threshold, @shares, @created_by, @signature);

-- name: DeleteRecovery :execrows
DELETE FROM org_recovery WHERE org_id = $1;

-- name: AddRecoveryShare :exec
INSERT INTO org_recovery_shares (org_id, recovery_id, custodian_id, ephemeral_key, ciphertext) VALUES ($1, $2, $3, $4, $5);

-- name: ListCustodians :many
SELECT s.custodian_id, u.username, u.display_name FROM org_recovery_shares s JOIN users u ON u.id = s.custodian_id
WHERE s.org_id = $1 ORDER BY u.username;

-- name: GetMyShare :one
SELECT * FROM org_recovery_shares WHERE org_id = $1 AND custodian_id = $2;

-- name: UpsertRecoveryWrap :exec
INSERT INTO org_recovery_wraps (org_id, recovery_id, project_id, environment_id, key_version, ephemeral_key, ciphertext)
VALUES (@org_id, @recovery_id, @project_id, @environment_id, @key_version, @ephemeral_key, @ciphertext)
ON CONFLICT (recovery_id, environment_id) DO UPDATE SET key_version = EXCLUDED.key_version,
    ephemeral_key = EXCLUDED.ephemeral_key, ciphertext = EXCLUDED.ciphertext;

-- name: DeleteEnvRecoveryWrap :exec
DELETE FROM org_recovery_wraps WHERE org_id = $1 AND environment_id = $2;

-- name: ListRecoveryWraps :many
SELECT w.*, p.name AS project_name, e.name AS environment_name FROM org_recovery_wraps w
JOIN projects p ON p.id = w.project_id JOIN environments e ON e.id = w.environment_id WHERE w.org_id = $1;

-- name: ListUncoveredEnvironments :many
SELECT e.id, e.project_id, e.key_version FROM environments e
JOIN environment_key_wraps w ON w.environment_id = e.id AND w.user_id = @user_id
WHERE e.org_id = @org_id AND NOT EXISTS (SELECT 1 FROM org_recovery_wraps r WHERE r.environment_id = e.id AND r.key_version = e.key_version);

-- name: CreateRecoveryRequest :exec
INSERT INTO org_recovery_requests (id, org_id, recovery_id, requested_by, reason) VALUES ($1, $2, $3, $4, $5);

-- name: ListRecoveryRequests :many
SELECT r.*, u.username, u.display_name, u.enc_public_key, u.sign_public_key, u.identity_signature,
    (SELECT count(*) FROM org_recovery_approvals a WHERE a.request_id = r.id) AS approvals,
    EXISTS (SELECT 1 FROM org_recovery_approvals a WHERE a.request_id = r.id AND a.custodian_id = @user_id) AS approved_by_me
FROM org_recovery_requests r JOIN users u ON u.id = r.requested_by
WHERE r.org_id = @org_id AND r.closed_at IS NULL ORDER BY r.created_at DESC;

-- name: GetRecoveryRequest :one
SELECT * FROM org_recovery_requests WHERE org_id = $1 AND id = $2 AND closed_at IS NULL;

-- name: CloseRecoveryRequest :execrows
UPDATE org_recovery_requests SET closed_at = now() WHERE org_id = $1 AND id = $2 AND closed_at IS NULL;

-- name: AddRecoveryApproval :execrows
INSERT INTO org_recovery_approvals (org_id, request_id, custodian_id, ephemeral_key, ciphertext) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING;

-- name: ListRecoveryApprovals :many
SELECT * FROM org_recovery_approvals WHERE org_id = $1 AND request_id = $2;
