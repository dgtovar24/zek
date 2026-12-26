-- name: InitAuditHead :exec
INSERT INTO audit_heads (org_id, seq, hash) VALUES ($1, 0, $2) ON CONFLICT DO NOTHING;

-- name: LockAuditHead :one
SELECT * FROM audit_heads WHERE org_id = $1 FOR UPDATE;

-- name: GetAuditHead :one
SELECT * FROM audit_heads WHERE org_id = $1;

-- name: AdvanceAuditHead :exec
UPDATE audit_heads SET seq = $2, hash = $3 WHERE org_id = $1;

-- name: InsertAudit :exec
INSERT INTO audit_logs (id, org_id, seq, created_at, actor_type, actor_id, actor_name, action, resource_type, resource_id,
    project_id, environment_id, ip, source, user_agent, metadata, prev_hash, hash)
VALUES (@id, @org_id, @seq, @created_at, @actor_type, @actor_id, @actor_name, @action, @resource_type, @resource_id,
    @project_id, @environment_id, @ip, @source, @user_agent, @metadata, @prev_hash, @hash);

-- name: ListAudit :many
SELECT * FROM audit_logs WHERE org_id = @org_id
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id))
  AND (sqlc.narg(environment_id)::uuid IS NULL OR environment_id = sqlc.narg(environment_id))
  AND (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id))
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action))
  AND (sqlc.narg(since)::timestamptz IS NULL OR created_at >= sqlc.narg(since))
  AND (sqlc.narg(until)::timestamptz IS NULL OR created_at < sqlc.narg(until))
  AND (sqlc.narg(before_seq)::bigint IS NULL OR seq < sqlc.narg(before_seq))
ORDER BY seq DESC LIMIT @row_limit;

-- name: ListAuditActors :many
SELECT DISTINCT ON (actor_id) actor_id, actor_type, actor_name FROM audit_logs
WHERE org_id = @org_id AND actor_id IS NOT NULL AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id))
ORDER BY actor_id, seq DESC;

-- name: AuditChain :many
SELECT * FROM audit_logs WHERE org_id = @org_id AND seq > @after_seq ORDER BY seq LIMIT 1000;

-- name: ListAuditOrgs :many
-- Une las tres fuentes: así también se detecta una cadena borrada entera.
SELECT org_id FROM audit_logs UNION SELECT org_id FROM audit_heads UNION SELECT id FROM organizations ORDER BY 1;
