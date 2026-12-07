-- +goose Up
ALTER TABLE deployments ADD COLUMN host_port integer;

-- +goose Down
ALTER TABLE deployments DROP COLUMN host_port;