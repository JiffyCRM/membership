# Architecture

## Purpose

`membership` is the authorization and tenant-membership authority for
JiffyCRM. It answers:

1. Which organizations does a user belong to?
2. Which roles does a user hold inside an organization?
3. What effective permissions does a user have inside an organization?
4. Who can manage roles and members inside an organization?

It does not authenticate users or store profile data.

## System context

```mermaid
flowchart LR
    UI[ui / future BFF] -->|gRPC + x-user-id| MS[membership]
    Contact[contact-service] -->|CheckPermission| MS
    Deal[deal-service] -->|CheckPermission| MS
    MS -->|FindByEmail| IL[identity-link]
    MS -->|raw SQL| PG[(membership PostgreSQL)]
```

Rules:

- The browser never calls this service directly.
- The UI forwards `x-user-id` from the JWT session.
- Other services use `CheckPermission` / `CheckPermissions` or trust a future
  token that already contains permissions.
- `identity-link` is called only for invitation email → internal ID resolution.
- No service reads this service's database.

## Runtime components

```mermaid
flowchart TB
    Main[cmd/server] --> Config[internal/config]
    Main --> Hash[internal/hash]
    Main --> Auth[internal/auth]
    Main --> Identity[internal/identitylink]
    Main --> Store[internal/store]
    Main --> Service[internal/service]
    Main --> Server[internal/server]
    Server --> Service
    Service --> Store
    Service --> Identity
    Store --> Pool[pgxpool]
    Pool --> PG[(PostgreSQL)]
```

| Component | Responsibility |
| --- | --- |
| `cmd/server` | Config, pool, identity client, service wiring, gRPC lifecycle, signals |
| `cmd/migrate` | Embedded migration runner (`up` / `down`) |
| `internal/auth` | Extracts and validates `x-user-id`; context helper |
| `internal/config` | Environment loading and validation |
| `internal/domain` | Business logic (standalone functions, no gRPC dependencies) |
| `internal/domain/organization` | Organization CRUD logic |
| `internal/domain/permission` | Permission checking logic |
| `internal/domain/invitation` | Invitation management logic |
| `internal/domain/member` | Member management logic |
| `internal/domain/role` | Role management logic |
| `internal/domain/llm` | LLM provider key management logic |
| `internal/domain/mcp` | Model Context Protocol tool definitions |
| `internal/hash` | Email normalization + HMAC; invitation token generation |
| `internal/identitylink` | `IdentityService/FindByEmail` gRPC client |
| `internal/store` | Models, sentinel errors, store interface, pgx implementation |
| `internal/store/sql` | Embedded named SQL queries |
| `internal/sqlquery` | Named-query parser and loader |
| `internal/service` | gRPC handlers (thin wrappers over domain logic) |
| `internal/server` | gRPC server, health, recovery, interceptors |
| `internal/migrate` | Embedded migration discovery and transactional apply |
| `migrations` | Schema and seed data |

Dependency direction: `cmd` → `server` / `service` → `domain` → `store`.
`store` does not import gRPC; `domain` does not import gRPC; `service` does not import pgx.

## Request lifecycle

Every unary RPC passes through:

1. **Recovery interceptor** — panics become `Internal`, logged without payload.
2. **Logging interceptor** — method, status code, duration. Payloads and tokens
   are never logged.
3. **Auth interceptor** — reads exactly one `x-user-id` metadata value, parses
   it as a UUID, and stores it in context. Health checks are exempt.
4. **Handler validation** — UUIDs, names, slugs, colors, statuses, permission
   codes, tokens.
5. **Domain business logic** — domain package functions enforce business rules,
   validate input, check permissions, enforce hierarchy.
6. **Store operation** — parameterized SQL, usually in a transaction.
7. **Response mapping** — database rows become proto messages.
8. **Error mapping** — domain errors become stable gRPC codes.

## Organization bootstrap

`CreateOrganization` runs one transaction:

1. Insert `organization`.
2. Insert `@everyone` (`position = 0`, `is_everyone = true`) with the read
   permissions from `internal/permission.Everyone`.
3. Insert `Owner` (`position = 1000000`) with the `*` permission.
4. Insert the creator as an active `organization_member`.
5. Insert the owner `user_role` assignment.

Any failure rolls back all five steps. The slug unique index is the arbiter for
duplicate slugs.

## Authorization model

Authorization has three independent gates:

### 1. Active membership + permission

`authorize` loads the caller's membership and requires `status = active`, then
loads effective permissions. A missing membership or missing permission returns
`PermissionDenied`.

### 2. Strict hierarchy

Let `actorHighest` be the maximum position among the caller's explicitly
assigned roles. A target role or member is manageable only when its position is
strictly less than `actorHighest`.

Equal positions are never sufficient. This prevents users from editing
themselves or peers, and it naturally protects the `Owner` role at position
`1000000`.

### 3. Permission subset

When creating, editing, assigning, or inviting with roles, every permission on
the affected role must already be held by the caller. This prevents privilege
escalation through role creation or assignment.

The `*` permission is not assignable through any API. Only the bootstrap
`Owner` role receives it.

## Role positions

| Position | Meaning |
| --- | --- |
| `0` | `@everyone` |
| `1..999999` | Custom roles |
| `1000000` | `Owner` |

- `CreateRole` with an explicit position requires `1 <= position < actorHighest`
  and a free slot.
- `CreateRole` without a position chooses the highest free slot below the
  caller's highest role.
- `ReorderRoles` accepts the complete set of roles below the caller's highest
  role, ordered lowest → highest, and rewrites them to positions `1..N`.
- `ReorderRoles` uses a deferrable unique constraint for the position swap
  inside one transaction.
- `@everyone` is excluded from reorder and deletion.

## Permission calculation

Effective permissions are the union of:

- permissions from every explicitly assigned role via `user_role`;
- permissions from the organization's `@everyone` role.

Inactive members produce an empty set. The `*` wildcard expands to every
concrete permission code at query time, so new permission codes automatically
apply to owners.

`CheckPermission` / `CheckPermissions` use the same calculation. Unknown
well-formed codes simply evaluate to `false`; malformed codes or `*` are
rejected with `InvalidArgument`.

## Permission cache

The service keeps a process-local cache of effective permission sets:

- Key: `(organization_id, internal_id)`.
- TTL: 30 seconds.
- Invalidated organization-wide on:
  - role create / update / delete / reorder
  - role assign / remove
  - member remove / status change
  - invitation acceptance

The cache is not shared between replicas. Cross-replica staleness is bounded by
the TTL. Do not introduce a shared cache without a distributed invalidation
mechanism.

## Invitations

### Create

1. Validate the email locally.
2. Resolve whether the email already belongs to an internal user through
   `identity-link.FindByEmail`.
3. If the user is already a member, return `AlreadyExists`.
4. Validate invitation roles with hierarchy and permission-subset rules.
5. Generate a 32-byte token; store only its SHA-256 digest.
6. Store the email HMAC digest, expiration, inviter, and role rows.
7. Return the plaintext token exactly once.

Email delivery is out of scope.

### Accept

1. Hash the token and load the invitation.
2. Require `pending` and unexpired.
3. If the inviter's lookup already resolved an `internal_id`, require the caller
   to match it.
4. Otherwise require the invited email, compare its HMAC, and confirm through
   `identity-link.FindByEmail` that the email belongs to the caller.
5. In one transaction, create the active membership, copy invitation roles into
   `user_role`, and mark the invitation accepted.

Expired pending invitations are marked `expired` lazily when a new invitation is
created for the same organization + email hash.

## Tenant isolation

- Every tenant table has `organization_id`.
- `user_role` references `organization_member (organization_id, internal_id)`
  and `role (organization_id, role_id)`.
- `organization_invitation_role` references the invitation and role with the
  same `organization_id`.
- Application queries always include `organization_id`.
- Store tests verify that a role from organization A cannot be assigned in
  organization B.

These composite foreign keys make cross-tenant links a database error even if
application validation is bypassed.

## Health and shutdown

- gRPC health service is registered under the empty service name.
- Initial state is `NOT_SERVING`.
- A background loop pings the database every 5 seconds with a 2-second timeout.
- `SIGINT` / `SIGTERM` triggers `GracefulStop`; in-flight RPCs have 10 seconds
  before a forced stop.
- Startup fails fast if configuration is invalid or the database is unreachable.

## Design decisions

| Decision | Rationale | Consequence |
| --- | --- | --- |
| Dedicated database | Enforces service ownership | Provision `membership` separately |
| Embedded named SQL files | Queries are reviewable separately from Go; no ORM | Query names must match the embedded blocks |
| `internal_id` only | No PII duplication from identity-link | Callers must resolve profiles elsewhere |
| Discord-style multiple roles | Flexible enterprise roles | Effective permissions require a union query |
| Integer positions | Simple hierarchy | Reorder needs a deferrable unique constraint |
| `*` wildcard for Owner | New permissions need no owner backfill | `*` must never be assignable |
| Process-local permission cache | Cheap hot path | Bounded cross-replica staleness |
| Invitation email HMAC | No plaintext PII | Secret must stay stable for pending invites |
| Token digest only | Database leak cannot be replayed | Plaintext token returned once |
| Lazy invitation expiry | No background worker in v1 | Pending unique index needs pre-insert cleanup |

## Known limitations

- No TLS, mTLS, caller authentication, or rate limiting.
- No audit log.
- No metrics or tracing.
- No soft-delete for organizations or members.
- No pagination on member/invitation lists; intended for v1 team sizes.
- Organization suspension is metadata only; it does not gate permissions yet.
- Permission cache may be stale across replicas for up to 30 seconds.
- Invitation acceptance does not re-validate role hierarchy if roles changed
  after invitation creation; the invitation is an authorized snapshot.
- The service does not send invitation emails.
