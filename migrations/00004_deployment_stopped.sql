-- +goose Up
-- "stopped": the app was live and was taken down on purpose. Like
-- "superseded", it can be brought back by redeploying its image.
ALTER TABLE deployments DROP CONSTRAINT deployments_status_check;
ALTER TABLE deployments ADD CONSTRAINT deployments_status_check
    CHECK (status IN ('queued', 'building', 'deploying', 'live',
                      'failed', 'superseded', 'canceled', 'stopped'));

-- +goose Down
UPDATE deployments SET status = 'superseded' WHERE status = 'stopped';
ALTER TABLE deployments DROP CONSTRAINT deployments_status_check;
ALTER TABLE deployments ADD CONSTRAINT deployments_status_check
    CHECK (status IN ('queued', 'building', 'deploying', 'live',
                      'failed', 'superseded', 'canceled'));
