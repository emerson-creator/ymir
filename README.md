# Ymir

A self-hosted platform for deploying apps from Git to your own server. Point it at a repository with a Dockerfile and Ymir builds the image, starts the container, gives it an HTTPS address and keeps a history you can roll back through, with every build streamed live to the dashboard.

Think Render or Heroku, running on a VPS you control.

[![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)](https://go.dev/) [![React](https://img.shields.io/badge/React-2025?logo=react&logoColor=61DAFB&color=20232a)](https://react.dev/) [![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org/) [![PostgreSQL](https://img.shields.io/badge/PostgreSQL-4169E1?logo=postgresql&logoColor=white)](https://www.postgresql.org/) [![Docker](https://img.shields.io/badge/Docker-2496ED?logo=docker&logoColor=white)](https://www.docker.com/) [![Nginx](https://img.shields.io/badge/Nginx-009639?logo=nginx&logoColor=white)](https://nginx.org/)

**Live:** [ymir.emersonic.dev](https://ymir.emersonic.dev)

## Demo

https://github.com/user-attachments/assets/327907bb-eba0-40ed-abbb-210f3921cab4

![Deploying an app with Ymir: create it from a repo, watch the build log stream, and open it live](docs/ymir-deploy.gif)

## What it does

- **Deploys from Git.** Give it a public repository, a branch and a port; Ymir clones it, builds the Dockerfile and runs it.
- **Zero-downtime deploys.** The new version must pass a health check and receive traffic before the old one is stopped.
- **Instant rollbacks.** Every deployment keeps its image, so going back to a previous version takes seconds, with no rebuild.
- **Live build logs.** Output streams to the browser as it is written, and resumes where it left off if the connection drops.
- **Encrypted environment variables.** Stored with AES-GCM and handed to the container at start, never written to process arguments.
- **An address per app.** Each app is served at `https://<name>.ymir.emersonic.dev` through Ymir's own reverse proxy.
- **Stop, start and delete.** Stopping keeps the image for a fast restart; deleting removes the container, images, logs and data.
- **Resource limits.** Every app runs with capped memory, CPU and process count, so one app can't starve the others.

| Apps | Deployment history | Environment |
|---|---|---|
| ![Apps overview](docs/screenshots/apps.png) | ![Deployment history](docs/screenshots/app-deployments.png) | ![Environment variables](docs/screenshots/app-environment.png) |

## How it works

Ymir is a single Go binary with the React dashboard embedded in it. PostgreSQL holds all state, Docker runs the apps, and Nginx terminates TLS in front.

```mermaid
flowchart LR
    you(["Browser"]) --> nginx

    subgraph vps["VPS"]
        nginx["Nginx<br/>TLS, wildcard cert"]
        subgraph ymir["Ymir, one Go binary"]
            direction TB
            api["API + dashboard<br/>:8080"]
            workers["Deploy workers"]
            proxy["Reverse proxy<br/>:8000"]
            api -. "wakes" .-> workers
        end
        subgraph net["Docker network: ymir-apps"]
            direction TB
            app1["hello"]
            app2["calculadora"]
        end
    end

    db[("PostgreSQL<br/>Neon")]
    gh[("GitHub")]

    nginx -->|"ymir.emersonic.dev"| api
    nginx -->|"&lt;app&gt;.ymir.emersonic.dev"| proxy
    proxy -->|"by container name"| net
    workers -->|"build and run<br/>through Docker"| net
    workers -->|"git clone"| gh
    ymir --> db

    classDef core stroke:#4fb3cf,stroke-width:2px
    class api,workers,proxy core
```

Every deployment moves through a small state machine. Illegal transitions are rejected in code (`internal/deploy/status.go`) and by a database constraint.

```mermaid
stateDiagram-v2
    direction LR
    [*] --> queued
    queued --> building
    building --> deploying: image built
    queued --> deploying: rollback
    deploying --> live: health check passed
    live --> superseded: newer version live
    live --> stopped: stopped by user
    queued --> canceled: newer request
    building --> failed
    deploying --> failed

    classDef ok stroke:#4fb3cf,stroke-width:2px
    classDef bad stroke:#e5534b,stroke-width:2px
    class live ok
    class failed bad
```

A deploy never drops a request: the new version has to answer before it gets traffic, and the old one is stopped only after the proxy has switched.

```mermaid
sequenceDiagram
    autonumber
    actor You
    participant API
    participant W as Worker
    participant DB as PostgreSQL
    participant D as Docker
    participant V2 as New container
    participant P as Proxy

    You->>API: Deploy
    API->>DB: queue deployment
    API-)W: wake up
    W->>DB: claim it (SKIP LOCKED)
    W->>D: git clone, docker build
    W->>D: start the new version next to the old one
    loop until it answers
        W->>V2: GET /
    end
    W->>DB: new version live, old one superseded (one transaction)
    W->>P: reload routes
    Note over P,V2: traffic now reaches the new version
    W->>D: stop the old container
```

## Engineering notes

The parts I found most interesting to get right:

- **A job queue in Postgres.** Workers claim deployments with `SELECT … FOR UPDATE SKIP LOCKED`, so two workers never take the same job and none waits on another. No Redis or RabbitMQ to operate, and the queue can't disagree with the deployment table because it *is* the deployment table.
- **Concurrency without surprises.** Status updates only apply if the row is still in the expected state (optimistic concurrency), and promotions lock the app row so a partial unique index (`one live deployment per app`) is never violated by two deploys finishing at once.
- **A lock-free routing table.** The proxy swaps an immutable map through `atomic.Pointer` on every reload (copy-on-write), so requests read routes without locks.
- **Live logs over SSE.** Each log line is an event whose id is its byte offset in the file; browsers reconnect with `Last-Event-ID` and the stream resumes exactly there. Readers are woken by closing a channel, which broadcasts to every waiting goroutine at once.
- **Secrets.** Environment variables are encrypted with AES-GCM using the app and variable name as additional authenticated data, so a ciphertext copied to another row fails to decrypt. They reach Docker through a `0600` env file, not `--env` flags visible in `ps`.
- **A database that can sleep.** The production database (Neon) scales to zero after a few idle minutes. Instead of polling every couple of seconds, the API signals the workers when a deployment is queued, so polling is a rare safety net and the database stays asleep when nothing happens.
- **Isolation.** In production, apps join their own Docker network and are reached by container name: no host ports are published, routes survive container restarts, and apps can't reach the other services on the server.

## Tech stack

| Area | Choice |
|---|---|
| Backend | Go: `net/http` (no framework), `log/slog`, `pgx`, `sqlc`, `goose` |
| Frontend | React, TypeScript, Vite, TanStack Query, React Router |
| Data | PostgreSQL (Neon in production) |
| Runtime | Docker (BuildKit for builds) |
| Edge | Nginx with a wildcard Let's Encrypt certificate (DNS-01 challenge) |

## Running it locally

Requirements: Go 1.27, Node 22, Docker, [sqlc](https://sqlc.dev) and [goose](https://github.com/pressly/goose).

```bash
# 1. A .env file at the repository root (read by the Makefile)
echo "YMIR_SECRET_KEY=$(openssl rand -base64 32)" > .env

# 2. Database
make db-up          # Postgres in Docker
make migrate-up

# 3. Dashboard dependencies
cd web && npm ci && cd ..

# 4. Run (two terminals)
make run            # API on :8080, app proxy on :8000
make web-dev        # dashboard on http://localhost:5173
```

Deployed apps are served at `http://<name>.ymir.localhost:8000`; `*.localhost` resolves to your machine without any DNS setup.

An app needs a `Dockerfile` at the repository root and must listen on the port it is given (Ymir also passes it as `PORT`).

```bash
make test           # Go tests
make build          # production binary with the dashboard embedded, in bin/
```

## Configuration

All settings are environment variables.

| Variable | Default | |
|---|---|---|
| `YMIR_DATABASE_URL` | — | PostgreSQL connection string. Required. |
| `YMIR_SECRET_KEY` | — | 32 random bytes, base64. Encrypts env vars. Required. |
| `YMIR_HTTP_ADDR` | `:8080` | API and dashboard. |
| `YMIR_PROXY_ADDR` | `:8000` | Proxy for deployed apps. |
| `YMIR_APPS_DOMAIN` | `ymir.localhost` | Apps are served at `<name>.<domain>`. |
| `YMIR_APPS_HTTPS` | `false` | Set to `true` behind a TLS-terminating proxy. |
| `YMIR_DOCKER_NETWORK` | — | Run apps on this network instead of publishing ports (use when Ymir runs in a container). |
| `YMIR_WORKERS` | `2` | Deployments built in parallel. |
| `YMIR_POLL_INTERVAL` | `2s` | Safety-net polling for queued deployments. |
| `YMIR_ROUTES_REFRESH` | `30s` | Safety-net reload of proxy routes. |
| `YMIR_APP_MEMORY` | `512m` | Memory limit per app (`none` to disable). |
| `YMIR_APP_CPUS` | `1` | CPU limit per app (`none` to disable). |
| `YMIR_APP_PIDS` | `512` | Process limit per app. |
| `YMIR_DATA_DIR` | `./data` | Where deployment logs are kept. |

## Production

Ymir runs in Docker on a single VPS, next to other services:

- [`docker-compose.prod.yml`](docker-compose.prod.yml) builds the image and mounts the Docker socket so Ymir can build and run apps on the host.
- [`deploy/nginx/ymir.conf`](deploy/nginx/ymir.conf) sends `ymir.emersonic.dev` to the dashboard and `*.ymir.emersonic.dev` to the app proxy.
- One Let's Encrypt certificate covers both names, issued through the DNS-01 challenge (a wildcard certificate can't be validated over HTTP) and renewed by cron.
- Migrations are applied with `goose` against the production database before deploying a new version.

## Project layout

```
cmd/ymir/            entry point: wires everything and handles shutdown
internal/api/        HTTP API, SSE log streaming, serves the embedded dashboard
internal/deploy/     workers, state machine, stop/delete, health checks
internal/build/      git clone + docker build
internal/container/  the Runtime interface and its Docker implementation
internal/proxy/      host-based reverse proxy
internal/logstream/  live log broadcasting and line reading
internal/envvars/    environment variable service
internal/secrets/    AES-GCM encryption
internal/store/      PostgreSQL access (queries compiled by sqlc)
migrations/          schema, applied with goose
web/                 React dashboard, embedded into the binary at build time
```

## Limits

Ymir is a portfolio project and runs on a single server. It deploys public repositories with a Dockerfile, builds are not resource-limited (they run inside the Docker daemon), and the dashboard has no login: it is open as a demo.
