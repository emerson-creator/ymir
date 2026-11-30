-- +goose Up
CREATE TABLE apps (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- name doubles as the subdomain: <name>.ymir.example.com
    name            text NOT NULL UNIQUE
                    CHECK (name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    kind            text NOT NULL DEFAULT 'web' CHECK (kind IN ('web', 'static')),
    repo_url        text NOT NULL,
    branch          text NOT NULL DEFAULT 'main',
    dockerfile_path text NOT NULL DEFAULT 'Dockerfile',
    build_command   text,
    start_command   text,
    port            integer CHECK (port BETWEEN 1 AND 65535), -- NULL for static sites
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE deployments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id       uuid NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    status       text NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'building', 'deploying', 'live',
                                   'failed', 'superseded', 'canceled')),
    trigger      text NOT NULL DEFAULT 'manual'
                 CHECK (trigger IN ('manual', 'push', 'rollback')),
    commit_sha   text,
    image_ref    text,
    container_id text,
    rollback_of  uuid REFERENCES deployments (id) ON DELETE SET NULL,
    error        text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    started_at   timestamptz,
    finished_at  timestamptz
);

-- Workers pick the oldest queued job (ADR 0003).
CREATE INDEX deployments_queue_idx ON deployments (created_at) WHERE status = 'queued';
-- Deployment history per app, newest first.
CREATE INDEX deployments_app_history_idx ON deployments (app_id, created_at DESC);
-- At most one live deployment per app (ADR 0006).
CREATE UNIQUE INDEX deployments_one_live_per_app ON deployments (app_id) WHERE status = 'live';

CREATE TABLE env_vars (
    app_id           uuid NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    key              text NOT NULL CHECK (key ~ '^[A-Za-z_][A-Za-z0-9_]*$'),
    value_ciphertext bytea NOT NULL, -- AES-GCM encrypted (M4)
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, key)
);

CREATE TABLE domains (
    hostname     text PRIMARY KEY,
    app_id       uuid NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    is_generated boolean NOT NULL DEFAULT false, -- true for <name>.ymir.<base-domain>
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE domains;
DROP TABLE env_vars;
DROP TABLE deployments;
DROP TABLE apps;