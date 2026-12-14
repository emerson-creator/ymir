-- name: CreateApp :one
INSERT INTO apps (name, kind, repo_url, branch, dockerfile_path, port)
VALUES (@name, @kind, @repo_url, @branch, @dockerfile_path, @port)
RETURNING *;

-- name: GetApp :one
SELECT * FROM apps WHERE id = @id;

-- name: ListApps :many
SELECT * FROM apps ORDER BY created_at DESC;

-- name: LockApp :one
-- Serializes operations on one app (e.g. promoting a deployment to live).
SELECT id FROM apps WHERE id = @id FOR UPDATE;

-- name: DeleteApp :exec
-- Deployments and env vars go too (ON DELETE CASCADE).
DELETE FROM apps WHERE id = @id;
