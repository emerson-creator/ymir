-- name: EnqueueDeployment :one
INSERT INTO deployments (app_id, trigger)
VALUES (@app_id, @trigger)
RETURNING *;

-- name: ClaimNextDeployment :one
-- Atomically takes the oldest queued deployment. SKIP LOCKED makes
-- concurrent workers skip rows another worker is claiming instead of waiting.
-- Rollbacks reuse an existing image, so they skip straight to 'deploying'.
UPDATE deployments
SET status = CASE WHEN trigger = 'rollback' THEN 'deploying' ELSE 'building' END,
    started_at = now()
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

-- name: SupersedeLiveDeployment :many
UPDATE deployments
SET status = 'superseded'
WHERE app_id = @app_id AND status = 'live'
RETURNING *;

-- name: SetDeploymentBuild :exec
UPDATE deployments
SET commit_sha = @commit_sha, image_ref = @image_ref
WHERE id = @id;

-- name: SetDeploymentContainer :exec
UPDATE deployments
SET container_id = @container_id, host_port = @host_port, address = @address
WHERE id = @id;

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

-- name: ListLiveRoutes :many
-- What the reverse proxy needs: which app is live at which address.
SELECT a.name AS app_name, d.address
FROM deployments d
JOIN apps a ON a.id = d.app_id
WHERE d.status = 'live' AND d.address IS NOT NULL;

-- name: ListLiveContainers :many
-- Live containers with the app port they listen on, for reconciling host
-- ports after Docker restarts a container (it gets a new ephemeral port).
SELECT d.id, d.container_id, d.host_port, a.port AS app_port
FROM deployments d
JOIN apps a ON a.id = d.app_id
WHERE d.status = 'live' AND d.container_id IS NOT NULL AND a.port IS NOT NULL;

-- name: UpdateDeploymentHostPort :exec
UPDATE deployments
SET host_port = @host_port, address = @address
WHERE id = @id;

-- name: GetDeployment :one
SELECT * FROM deployments WHERE id = @id;

-- name: EnqueueRollback :one
-- A rollback is a new deployment that reuses the image of an older one.
INSERT INTO deployments (app_id, trigger, rollback_of, image_ref, commit_sha)
VALUES (@app_id, 'rollback', @rollback_of, @image_ref, @commit_sha)
RETURNING *;

-- name: CancelQueuedDeployments :execrows
-- Only the newest request matters: older ones still waiting are dropped.
UPDATE deployments
SET status = 'canceled',
    error = 'canceled: a newer deployment was requested',
    finished_at = now()
WHERE app_id = @app_id AND status = 'queued';

-- name: ListLatestDeployments :many
-- The most recent deployment of every app, for the apps overview.
SELECT DISTINCT ON (app_id) *
FROM deployments
ORDER BY app_id, created_at DESC;

-- name: GetLatestDeployment :one
SELECT * FROM deployments
WHERE app_id = @app_id
ORDER BY created_at DESC
LIMIT 1;

-- name: GetLiveDeployment :one
SELECT * FROM deployments
WHERE app_id = @app_id AND status = 'live';

-- name: CountRunningDeployments :one
-- Deployments a worker is executing right now.
SELECT count(*) FROM deployments
WHERE app_id = @app_id AND status IN ('building', 'deploying');

-- name: ListAllDeploymentsByApp :many
SELECT * FROM deployments WHERE app_id = @app_id;
