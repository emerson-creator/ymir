-- name: EnqueueDeployment :one
INSERT INTO deployments (app_id, trigger)
VALUES (@app_id, @trigger)
RETURNING *;

-- name: ClaimNextDeployment :one
-- Atomically takes the oldest queued deployment. SKIP LOCKED makes
-- concurrent workers skip rows another worker is claiming instead of waiting.
UPDATE deployments
SET status = 'building', started_at = now()
WHERE id = (
    SELECT id FROM deployments
    WHERE status = 'queued'
    ORDER BY created_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: UpdateDeploymentStatus :one
-- Only succeeds if the row is still in from_status (optimistic concurrency).
UPDATE deployments
SET status      = @to_status::text,
    error       = sqlc.narg(error_message),
    finished_at = CASE
        WHEN @to_status::text IN ('live', 'failed', 'canceled') THEN now()
        ELSE finished_at
    END
WHERE id = @id AND status = @from_status::text
RETURNING *;

-- name: SupersedeLiveDeployment :exec
UPDATE deployments
SET status = 'superseded'
WHERE app_id = @app_id AND status = 'live';

-- name: FailStuckDeployments :execrows
-- On startup: anything still building/deploying was interrupted by a restart.
UPDATE deployments
SET status = 'failed',
    error = 'interrupted: ymir restarted while this deployment was running',
    finished_at = now()
WHERE status IN ('building', 'deploying');

-- name: ListDeploymentsByApp :many
SELECT * FROM deployments
WHERE app_id = @app_id
ORDER BY created_at DESC
LIMIT 50;