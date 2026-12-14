-- +goose Up
-- Where the proxy reaches a deployment: "127.0.0.1:49153" when the app port is
-- published on the host (development), "ymir-hello-1a2b3c4d:8080" when the
-- container sits on a Docker network next to Ymir (production).
ALTER TABLE deployments ADD COLUMN address text;

UPDATE deployments SET address = '127.0.0.1:' || host_port WHERE host_port IS NOT NULL;

-- +goose Down
ALTER TABLE deployments DROP COLUMN address;
