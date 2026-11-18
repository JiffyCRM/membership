# Membership Service

Go + gRPC + PostgreSQL service that owns JiffyCRM organizations, membership,
Discord-style roles, role hierarchy, effective permissions, and invitations.

The User Interface and other backend services call this service over gRPC.
The current user is supplied through the `x-user-id` metadata key (the opaque
`internal_id` from `identity-link`, which is stored in the UI JWT session).

## Responsibilities

- Organizations (tenants) and their lifecycle status
- Organization membership (`organization_member`)
- Roles with integer hierarchy (`position`) and multiple roles per user
- Global permission catalogue and role ↔ permission mappings
- Effective permission calculation (union of assigned roles + `@everyone`)
- Invitations with role preselection

Not owned here: user profiles, authentication/session issuance, custom tenant
configuration, CRM entities, billing, or audit logs.

## Key guarantees

- Every tenant row is scoped by `organization_id`; composite foreign keys make
  cross-organization role or membership links impossible.
- The only permanent user identifier is `internal_id`. No plaintext email,
  name, or avatar is stored.
- Invitation emails are stored only as a keyed `HMAC-SHA256` digest
  (`INVITATION_HMAC_SECRET`) and are never returned by an RPC.
- Role hierarchy rules are enforced on every role, member, and invitation
  mutation. A user can only act strictly below their highest role.
- A role manager can never grant a permission they do not hold themselves.
- The bootstrap `Owner` role holds `*`, which expands to the full catalogue at
  permission-check time. New permission codes are therefore automatically
  granted to owners.
- Multi-row writes are transactional and protected by per-organization
  advisory locks. Role positions are unique per organization.

## Documentation

Full documentation is in [`docs/`](docs/):

| Document | Contents |
| --- | --- |
| [Documentation index](docs/README.md) | Map of all documents |
| [Architecture](docs/architecture.md) | Components, flows, hierarchy, caching, decisions |
| [API reference](docs/api.md) | Every RPC, validation, status codes, grpcurl examples |
| [Data model](docs/data-model.md) | Tables, constraints, indexes, transactions |
| [Security](docs/security.md) | Threat model, PII rules, hierarchy, token handling |
| [Operations](docs/operations.md) | Configuration, provisioning, deployment, troubleshooting |
| [Development](docs/development.md) | Local setup, tests, proto generation, migrations |
| [Versioning](docs/versioning.md) | `VERSION`, bump procedure, compatibility policy |
| [AGENTS.md](AGENTS.md) | Source of truth and rules for coding agents |

## Layout

```text
api/proto/membership/v1/membership.proto   gRPC contract
api/proto/identity/v1/identity.proto       Vendored identity-link client contract
api/membership/v1/                         Generated membership stubs
api/identity/v1/                           Generated identity stubs
cmd/server/                                gRPC server entrypoint
cmd/migrate/                               Migration runner (up/down)
internal/auth/                             x-user-id interceptor and context helpers
internal/config/                           Environment configuration
internal/hash/                             Email normalization + HMAC, invitation tokens
internal/identitylink/                     identity-link FindByEmail client
internal/migrate/                          Embedded migration runner
internal/permission/                       Permission code constants
internal/server/                           gRPC wiring, health, interceptors
internal/service/                          Handlers, authorization, hierarchy, caching
internal/store/                            Store interface, models, pgx implementation
internal/store/sql/                        Embedded named SQL queries
internal/sqlquery/                         Embedded named-query loader
internal/migrate/sql/                      Embedded migration runner queries
migrations/                                Schema, seed catalogue, embedded files
docs/                                      Complete service documentation
AGENTS.md                                  Agent rules and invariants
VERSION                                    Single source of the service version
```

## Requirements

- Go 1.26.5+
- PostgreSQL 16+ (or Docker)
- `protoc` only when regenerating the API
- Docker for the local database and testcontainers integration tests
- A reachable `identity-link` gRPC service for invitation flows

## Configuration

| Variable | Required | Default | Notes |
| --- | --- | --- | --- |
| `DATABASE_URL` | yes | - | Dedicated `membership` database |
| `INVITATION_HMAC_SECRET` | yes | - | At least 32 bytes; never logged |
| `IDENTITY_LINK_ADDR` | no | `localhost:50051` | identity-link gRPC address |
| `GRPC_PORT` | no | `50052` | gRPC listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |

This service has its own database. It never reads another service's tables and
never uses `identity-link`'s email HMAC secret.

## Run locally

Start the dedicated Postgres container (host port `5434`):

```bash
docker compose up -d
```

Dev secrets are managed in Infisical. The repository is linked to the
`jiffycrm` project through `.infisical.yaml`.

```bash
infisical login
infisical init     # first time only; select jiffycrm
```

The Infisical `dev` environment must contain `DATABASE_URL` and
`INVITATION_HMAC_SECRET`. Then apply migrations and start the server:

```bash
infisical secrets-manager run --env=dev -- make migrate
infisical secrets-manager run --env=dev -- make run
```

Without Infisical:

```bash
export DATABASE_URL='postgres://membership:membership@localhost:5434/membership?sslmode=disable'
export INVITATION_HMAC_SECRET='replace-this-with-at-least-32-random-bytes'
export IDENTITY_LINK_ADDR='localhost:50051'
make migrate
make run
```

Generate a secret with `openssl rand -base64 48`.

Roll back the latest migration:

```bash
infisical secrets-manager run --env=dev -- go run ./cmd/migrate down
```

## API summary

All RPCs are unary and require `x-user-id` metadata, except the standard gRPC
health service.

| Group | RPCs |
| --- | --- |
| Organizations | `CreateOrganization`, `GetOrganization`, `UpdateOrganization`, `ListMyOrganizations` |
| Membership | `ListMembers`, `GetMember`, `RemoveMember`, `UpdateMemberStatus` |
| Roles | `CreateRole`, `UpdateRole`, `DeleteRole`, `ListRoles`, `ReorderRoles` |
| Assignment | `AssignRoles`, `RemoveRoles` |
| Authorization | `ListPermissions`, `GetEffectivePermissions`, `CheckPermission`, `CheckPermissions` |
| Invitations | `CreateInvitation`, `AcceptInvitation`, `ListInvitations`, `RevokeInvitation` |

Full request/response details are in [docs/api.md](docs/api.md).

## gRPC examples

Reflection and the standard health service are enabled.

```bash
USER_ID="$(uuidgen)"
grpcurl -plaintext localhost:50052 list
grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "name": "Acme",
  "slug": "acme"
}' localhost:50052 membership.v1.MembershipService/CreateOrganization

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{}' \
  localhost:50052 membership.v1.MembershipService/ListMyOrganizations

grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<organization-id>",
  "permission": "org.members.read"
}' localhost:50052 membership.v1.MembershipService/CheckPermission
```

## Bootstrap behavior

Creating an organization atomically:

1. inserts the organization,
2. creates `@everyone` at position `0` with read permissions,
3. creates `Owner` at position `1000000` with `*`,
4. adds the creator as an active member,
5. assigns the `Owner` role to the creator.

## Tests

```bash
make test
```

Unit tests cover configuration, email/token hashing, the auth interceptor,
validation, permission cache behavior, error mapping, and invitation
acceptance checks. Store integration tests use `testcontainers-go` with
`postgres:16-alpine` and skip automatically when Docker is unavailable.

To run integration tests against an existing disposable database:

```bash
TEST_DATABASE_URL='postgres://user:pass@host:5432/disposable?sslmode=disable' \
  go test ./internal/store -v
```

Warning: the tests truncate membership tables. Never point them at real data.

## Regenerate the API

```bash
make generate
```

The script installs pinned `protoc-gen-go` / `protoc-gen-go-grpc` versions and
generates both the membership and vendored identity contracts.

## Docker

```bash
make docker-build
```

The image contains the server and migration binaries. Run migrations before
starting the server:

```bash
docker run --rm --entrypoint /usr/local/bin/membership-migrate \
  -e DATABASE_URL='postgres://membership:membership@host.docker.internal:5434/membership?sslmode=disable' \
  membership:<version> up
```

## Security

`INVITATION_HMAC_SECRET` is mandatory and at least 32 bytes. Invitation tokens
are high-entropy secrets; only their SHA-256 digest is stored and the plaintext
token is returned once. The service does not implement TLS, mTLS, or caller
authentication in v1. Deploy it on a trusted network. See
[docs/security.md](docs/security.md) before exposing it outside the Compose
network.

## Out of scope for v1

- Custom organization settings, branding, feature flags
- Billing / seats
- Audit log
- Soft-deleted organizations
- Nested teams / sub-organizations
- REST endpoints
- Metrics and tracing
