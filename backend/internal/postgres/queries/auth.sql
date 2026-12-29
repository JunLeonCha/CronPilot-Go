-- name: GetCredentials :one
SELECT u.id::text AS id, u.email, w.id::text AS workspace_id,
       w.name AS workspace_name, m.role, u.password_hash
FROM users u
JOIN workspace_members m ON m.user_id = u.id
JOIN workspaces w ON w.id = m.workspace_id
WHERE u.email = sqlc.arg(email);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= now();

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = sqlc.arg(token_hash);
