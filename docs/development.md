# Development

## Prerequisites

- Go 1.26.5+
- Docker with Compose for local PostgreSQL and testcontainers
- `protoc` only when regenerating the API
- `grpcurl` for manual smoke tests
- A running `identity-link` for invitation smoke tests

## First-time setup

```bash
cd membership
docker compose up -d

export DATABASE_URL='postgres://membership:membership@localhost:5434/membership?sslmode=disable'
export INVITATION_HMAC_SECRET='0123456789abcdef0123456789abcdef'
export IDENTITY_LINK_ADDR='localhost:50051'

make migrate
make run
```

In another terminal:

```bash
grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check
```

## Repository layout

```text
AGENTS.md                              Hard constraints and agent rules
api/proto/membership/v1/               This service's wire contract
api/proto/identity/v1/                 Vendored identity-link contract
api/membership/v1/, api/identity/v1/   Generated Go stubs (checked in)
cmd/server/                            Server entrypoint
cmd/migrate/                           Migration entrypoint
internal/auth/                         x-user-id interceptor + context helper
internal/config/                       Environment loading
internal/hash/                         Email HMAC and invitation tokens
internal/identitylink/                 FindByEmail client
internal/permission/                   Permission code constants
internal/store/                        Store interface + pgx implementation
internal/store/sql/                    Embedded named SQL queries
internal/sqlquery/                     Embedded named-query loader
internal/service/                      Handlers, authorization, cache
internal/server/                       gRPC wiring and health
internal/migrate/                      Embedded migration engine
internal/migrate/sql/                  Embedded migration runner queries
migrations/                            Schema and seed data
scripts/generate.sh                    Proto generation
docs/                                  Documentation
```

Package rules:

- `internal/store` must not import gRPC or service packages.
- SQL lives in embedded `.sql` files, never inline in production Go. Each query is a
  `-- name: <query_name>` block; Go calls `query("<query_name>")`.
- `internal/sqlquery` parses and validates the embedded query files at startup.
- `internal/service` must not import pgx.
- Plaintext email must not appear in the store interface beyond
  `CreateInvitationInput.EmailHash` (already hashed by the service).
- SQL must use parameter binding; no request-value interpolation.
- Add a capability to the proto first, regenerate, then implement.
- Authorization decisions are centralized in `internal/service`.

## Package organization

Large packages are split by concern:

- `internal/store`: `organizations.go`, `members.go`, `roles.go`,
  `role_assignments.go`, `role_positions.go`, `role_queries.go`,
  `invitations.go`, `permissions.go`, plus shared `helpers.go`.
- `internal/service`: domain RPC files (`organization.go`, `member.go`,
  `role_crud.go`, `role_assignments.go`, `role_reorder.go`,
  `permission.go`, `invitation.go`) plus shared `membership.go`,
  `authorization.go`, `errors.go`, `mappers.go`, and `cache.go`.
- `internal/migrate`: `runner.go` (up/down), `files.go` (discovery), and
  `status.go` (locking and applied versions).

Prefer a new focused file over growing an existing file past a few hundred
lines. Generated protobuf files are exempt.

## Reading other repositories

The workspace contains sibling repositories. Treat them as **read-only**:

- `../ui` — session contract and gRPC client conventions
- `../overview` — stack layout, ports, architecture rules
- `../identity-link` — reference Go layout and `FindByEmail` contract

Never write into those repositories from this service's workflow. All changes
belong in `membership/`.

## Daily commands

| Command | Purpose |
| --- | --- |
| `make generate` | Regenerate protobuf stubs |
| `make migrate` | Apply migrations using `DATABASE_URL` |
| `make test` | Run unit and integration tests |
| `make test-unit` | Run tests under `internal/` (includes store tests) |
| `make test-integration` | Run store integration tests verbosely |
| `make run` | Run the server with the version injected |
| `make build` | Build `bin/membership` |
| `make docker-build` | Build the container image |
| `make version` | Print `VERSION` |

## Proto generation

Edit `api/proto/membership/v1/membership.proto`, then:

```bash
make generate
```

The script:

1. Verifies `protoc`.
2. Installs pinned `protoc-gen-go` and `protoc-gen-go-grpc` versions.
3. Generates both proto packages into the module.

Generated files are committed. Do not edit them manually.

The vendored `api/proto/identity/v1/identity.proto` must stay wire-compatible
with `identity-link`. Update it only when that service's contract changes.

## Tests

### Unit tests

```bash
go test ./internal/config ./internal/hash ./internal/auth ./internal/service
```

Coverage:

- Environment validation and secret redaction
- Email normalization, validation, HMAC determinism
- Invitation token generation and validation
- Auth interceptor metadata handling
- Name/slug/color/permission validation
- Hierarchy helpers
- Permission cache hit/invalidation behavior
- `CheckPermission(s)` and target override
- Invitation creation/acceptance checks
- Store error mapping

### Integration tests

```bash
go test ./internal/store -v
```

The test starts `postgres:16-alpine` with testcontainers and runs migrations. It
skips when Docker is unavailable.

To use an existing disposable database:

```bash
TEST_DATABASE_URL='postgres://user:pass@host:5432/disposable?sslmode=disable' \
  go test ./internal/store -v
```

Warning: tests truncate membership tables. Never point them at real data.

Store tests cover:

- Organization bootstrap (`@everyone`, `Owner`, membership, wildcard expansion)
- Organization listing and update
- Duplicate slug rejection
- Role create/update/reorder/delete
- Case-insensitive role name uniqueness
- Cross-organization role lookup rejection
- Invitation create/accept/revoke/expire
- Duplicate pending invitation rejection
- Multiple role assignment and effective permission union
- Cross-tenant role assignment rejection

### Race detector

```bash
go test -race ./internal/config ./internal/hash ./internal/auth ./internal/service
go test -race ./internal/store
```

### Manual smoke test

With identity-link running and a signed-in user ID:

```bash
USER_ID="<internal user uuid>"
ORG=$(grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{"name":"Acme"}' \
  localhost:50052 membership.v1.MembershipService/CreateOrganization | jq -r .organizationId)

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d "{\"organization_id\":\"${ORG}\"}" \
  localhost:50052 membership.v1.MembershipService/ListRoles

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d "{\"organization_id\":\"${ORG}\",\"permission\":\"org.roles.manage\"}" \
  localhost:50052 membership.v1.MembershipService/CheckPermission
```

## Adding a migration

1. Pick the next numeric version: `migrations/002_<name>.up.sql`.
2. Add the matching `.down.sql`.
3. Keep both transactional. Avoid `CREATE INDEX CONCURRENTLY` unless the runner
   is changed.
4. If adding a permission, insert it into `permission`, update
   `internal/permission/codes.go`, and decide which default roles receive it.
5. Update `docs/data-model.md` and any behavior docs.
6. Test:

```bash
DATABASE_URL=... go run ./cmd/migrate up
DATABASE_URL=... go run ./cmd/migrate down
DATABASE_URL=... go run ./cmd/migrate up
```

Migrations are embedded; rebuild after adding files.

## Adding an RPC or field

1. Edit the proto.
2. Run `make generate`.
3. Implement the handler in `internal/service`.
4. Add or extend store methods and their named SQL blocks under
   `internal/store/sql/`.
5. Add validation, authorization, hierarchy, and cache invalidation.
6. Add unit and integration tests.
7. Update `docs/api.md`, `docs/architecture.md`, and the README summary.
8. Bump `VERSION` if the public contract changes.

## Adding a permission

1. Add the seed row to a new migration.
2. Add the constant to `internal/permission/codes.go`.
3. Add it to `permission.Everyone` only if every member should have it.
4. Use it in the appropriate `authorize` call.
5. Document it in `AGENTS.md` and `docs/api.md`.

Owners hold `*`, so no owner backfill is required. Other roles need an explicit
grant.

## Code conventions

- Format with `gofmt`.
- Run `go vet ./...`.
- Wrap errors when crossing package boundaries.
- Return sentinel store errors for expected conditions.
- Centralize gRPC status mapping in `internal/service`.
- Use `slog`; JSON output in the server.
- Prefer explicit structs over maps.
- Document contracts and non-obvious invariants; avoid restating code.
- Never log request payloads, emails, or invitation tokens.

## Debugging

```bash
grpcurl -plaintext localhost:50052 list
grpcurl -plaintext localhost:50052 describe membership.v1.MembershipService
grpcurl -plaintext localhost:50052 describe membership.v1.CreateRoleRequest
```

Database inspection:

```sql
SELECT * FROM organization ORDER BY created_at DESC LIMIT 10;
SELECT organization_id, internal_id, status FROM organization_member LIMIT 20;
SELECT organization_id, name, position, is_everyone FROM role ORDER BY organization_id, position;
SELECT code FROM permission ORDER BY code;
SELECT invitation_id, organization_id, status, expires_at FROM organization_invitation ORDER BY created_at DESC;
```

Do not select or log plaintext email; there is none in the database.

## Common issues

| Issue | Resolution |
| --- | --- |
| Integration tests skip | Docker socket inaccessible; start Docker or set `TEST_DATABASE_URL` |
| `protoc: command not found` | Install `protoc` |
| Generated code does not compile | Re-run `make generate` |
| `FailedPrecondition: no free role position` | Reorder/delete roles or use a higher role |
| Permission change not visible immediately | Wait for the cache TTL or use a fresh process |
| `Unavailable` on invitation create | Start identity-link or fix `IDENTITY_LINK_ADDR` |
| Version prints `dev` | Use `make run` or `make build` |

## Pre-change checklist

1. Does this change expose email data? It must not.
2. Does it add a multi-row write? Wrap it in a transaction.
3. Does it add a uniqueness rule? Add a DB constraint and integration test.
4. Does it mutate roles/members/invitations? Apply hierarchy + subset rules.
5. Does it change the proto? Regenerate and assess compatibility.
6. Does it add or change SQL? Update the named embedded query files.
7. Does it change the schema? Add up/down migrations.
8. Does it change behavior? Update docs and `AGENTS.md` if invariants changed.
9. Does it change the public contract? Bump `VERSION`.
