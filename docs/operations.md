# Operations

## Configuration

| Variable | Required | Default | Notes |
| --- | --- | --- | --- |
| `DATABASE_URL` | yes | - | Dedicated membership database |
| `INVITATION_HMAC_SECRET` | yes | - | At least 32 bytes; never logged |
| `IDENTITY_LINK_ADDR` | no | `localhost:50051` | gRPC address of identity-link |
| `GRPC_PORT` | no | `50052` | Listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |

Startup fails fast when:

- `DATABASE_URL` is missing.
- `INVITATION_HMAC_SECRET` is shorter than 32 bytes.
- `GRPC_PORT` is not a valid TCP port.
- `LOG_LEVEL` is invalid.
- The database cannot be pinged within 10 seconds.

## Ports

| Service | Port |
| --- | --- |
| membership gRPC | `50052` |
| Local Postgres host port | `5434` |
| Container Postgres port | `5432` |

In the shared Compose stack, the UI and other services should use
`membership:50052`.

## Database provisioning

Create a dedicated database and roles:

```sql
CREATE ROLE membership_owner LOGIN PASSWORD '...';
CREATE DATABASE membership OWNER membership_owner;

CREATE ROLE membership_app LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE membership TO membership_app;
GRANT USAGE ON SCHEMA public TO membership_app;
ALTER DEFAULT PRIVILEGES FOR ROLE membership_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO membership_app;
```

For existing tables:

```sql
GRANT SELECT, INSERT, UPDATE, DELETE
    ON organization, organization_member, role, role_permission, permission,
       user_role, organization_invitation, organization_invitation_role
    TO membership_app;
```

Run migrations as `membership_owner`; run the server as `membership_app`.

## Local development database

```bash
docker compose up -d
```

This starts `membership-postgres` on `127.0.0.1:5434` with:

- user `membership`
- password `membership`
- database `membership`

Apply migrations:

```bash
export DATABASE_URL='postgres://membership:membership@localhost:5434/membership?sslmode=disable'
make migrate
```

## Migrations

```bash
make migrate
# or
DATABASE_URL=... go run ./cmd/migrate up

# roll back the newest migration
DATABASE_URL=... go run ./cmd/migrate down
```

The migration runner:

1. Acquires a PostgreSQL advisory lock.
2. Creates `schema_migrations` if absent.
3. Applies each pending version in its own transaction.
4. Releases the lock.

The server does not run migrations at startup. In Compose, use a one-shot
migration service that completes before the server starts.

## Docker

Build:

```bash
make docker-build
```

Run migrations:

```bash
docker run --rm --entrypoint /usr/local/bin/membership-migrate \
  -e DATABASE_URL='postgres://membership:membership@host.docker.internal:5434/membership?sslmode=disable' \
  membership:0.1.0 up
```

Run the server:

```bash
docker run --rm -p 50052:50052 \
  -e DATABASE_URL='postgres://membership:membership@host.docker.internal:5434/membership?sslmode=disable' \
  -e INVITATION_HMAC_SECRET='replace-with-at-least-32-random-bytes' \
  -e IDENTITY_LINK_ADDR='identity-link:50051' \
  membership:0.1.0
```

On Linux, add `--add-host=host.docker.internal:host-gateway` when reaching a
host database from a container.

## Compose integration

The `overview` repository owns the shared stack. A future service entry should
look like:

```yaml
membership-postgres:
  image: postgres:16-alpine
  environment:
    POSTGRES_USER: membership
    POSTGRES_PASSWORD: membership
    POSTGRES_DB: membership
  healthcheck:
    test: ["CMD-SHELL", "pg_isready -U membership -d membership"]
    interval: 5s
    timeout: 3s
    retries: 10
  networks: [jiffy]

membership-migrate:
  build: ../membership
  entrypoint: ["/usr/local/bin/membership-migrate", "up"]
  environment:
    DATABASE_URL: postgres://membership:membership@membership-postgres:5432/membership?sslmode=disable
  depends_on:
    membership-postgres:
      condition: service_healthy
  networks: [jiffy]

membership:
  build: ../membership
  ports:
    - "127.0.0.1:50052:50052"
  environment:
    DATABASE_URL: postgres://membership:membership@membership-postgres:5432/membership?sslmode=disable
    INVITATION_HMAC_SECRET: ${MEMBERSHIP_INVITATION_HMAC_SECRET:?Set at least 32 bytes}
    IDENTITY_LINK_ADDR: identity-link:50051
  depends_on:
    membership-postgres:
      condition: service_healthy
    membership-migrate:
      condition: service_completed_successfully
    identity-link:
      condition: service_started
  networks: [jiffy]
```

Do not modify the `overview` repository from this repository's workflow unless
the task explicitly includes stack integration.

## Health and readiness

- gRPC health service: `grpc.health.v1.Health/Check`, empty service name.
- Initial state: `NOT_SERVING`.
- A background loop pings PostgreSQL every 5 seconds.
- Ping failure switches to `NOT_SERVING` and logs a warning.
- Health checks do not require `x-user-id`.

```bash
grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check
```

Liveness should reflect the process. Readiness should call the health service.

## Shutdown

`SIGINT` / `SIGTERM`:

1. Stop accepting new RPCs with `GracefulStop`.
2. Allow up to 10 seconds for in-flight calls.
3. Force `Stop` on timeout.
4. Close the identity-link connection and database pool.

## Observability

v1 logs structured JSON via `slog`:

- startup configuration summary (secrets redacted)
- one line per RPC: method, code, duration
- panic logs with method
- database health failures
- internal store errors with method and error

No request payloads, emails, tokens, or permission dumps are logged.

Metrics and tracing are not implemented.

## Backup and recovery

Back up the dedicated database, including:

- `organization`
- `organization_member`
- `role`
- `role_permission`
- `permission`
- `user_role`
- `organization_invitation`
- `organization_invitation_role`
- `schema_migrations`

Invitation email hashes are present. Protect backups like credential material.
Losing `INVITATION_HMAC_SECRET` makes pending invitation emails unmatchable.

Restore order is handled by `pg_restore`; rerun `cmd/migrate up` after a restore
to confirm the schema version.

## Troubleshooting

| Symptom | Likely cause | Resolution |
| --- | --- | --- |
| `Unauthenticated` | Missing/duplicate `x-user-id` | Send exactly one valid UUID |
| `PermissionDenied` after role change | Permission cache TTL | Wait up to 30s or retry through another replica |
| `FailedPrecondition: no free role position` | Highest role has no free slot below it | Reorder/delete roles or use a higher role |
| `Aborted` | Concurrent role mutation | Retry |
| `Unavailable` on invitation | identity-link unreachable | Start identity-link or check `IDENTITY_LINK_ADDR` |
| Integration tests skip | Docker unavailable | Start Docker or set `TEST_DATABASE_URL` |
| Migrations not found | Binary built before SQL files added | Rebuild the migration binary |
| `role_position_check` violation | Old schema without deferrable constraint | Recreate the database or apply the current migration |
| Version prints `dev` | Built without ldflags | Use `make run` / `make build` |

## Production checklist

- [ ] Dedicated database and least-privilege runtime role
- [ ] Migrations run as a separate owner role
- [ ] `INVITATION_HMAC_SECRET` generated with at least 32 random bytes
- [ ] Secret stored in a secret manager, not in Git
- [ ] `IDENTITY_LINK_ADDR` points at the in-network identity service
- [ ] TLS/mTLS or a service mesh in front of the gRPC port
- [ ] Ingress restricted to the UI/BFF and authorized services
- [ ] Reflection disabled or restricted
- [ ] Backups and restore procedure tested
- [ ] Health probe wired to `grpc.health.v1.Health`
- [ ] Log aggregation does not capture request payloads
