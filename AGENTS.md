# AGENTS.md — Organization Service (`membership`)

> This file is the source of truth for any coding agent working on this service.
> Read it fully before writing code. If code and this document disagree, open an
> issue instead of guessing; do not silently bend the rules below.

## 1. Service Purpose

This service owns **organizations (tenants), membership, Discord-style roles,
role hierarchy, permissions, and invitations** for JiffyCRM.

It is the source of truth for:

- Which users belong to which organization
- What roles a user has inside an organization
- What effective permissions a user has inside an organization

It does **not** own:

- User profile data (name, avatar) — that stays in the `user` service
- Authentication, sessions, or JWT issuance — that stays in the UI / future
  `auth-service`
- Custom tenant configuration, branding, or feature flags — future Tenant
  Config service
- CRM business entities (contacts, deals, pipelines, etc.)

Planned name in the JiffyCRM catalog: `membership`.

## 2. Hard Constraints (Non-Negotiable)

### Data ownership

- This service has its **own dedicated PostgreSQL database**
  (`membership`).
- **Never** read from or write to another service's tables or database.
- **Never** store plaintext email, name, avatar, or any other PII.
  - The only permanent user identifier is the opaque `internal_id` (UUID)
    produced by `identity-link`.
  - Emails are accepted only as transient request inputs for invitations. Only
    a raw `HMAC-SHA256` digest (`email_hash`) may be stored, and it is never
    returned by an RPC.
- All tenant-owned rows **must** carry `organization_id`.
- Composite foreign keys enforce that roles, memberships, and invitation-role
  rows cannot point across organizations.

### Identity

- The only user identifier allowed in this service is the opaque `internal_id`
  (UUID) produced by `identity-link`.
- The current user comes from the UI JWT session (`session.user.id`) and is
  passed to this service as gRPC metadata `x-user-id`.
- A server-side unary interceptor validates and stores it in
  `context.Context`; handlers use `auth.UserIDFromContext(ctx)`.
- Do **not** invent another user ID scheme.

### Communication

- The browser never talks to this service directly.
- The UI and other services call this service over **gRPC only**. No REST, no
  GraphQL, no database sharing.
- Email → `internal_id` resolution is performed by calling
  `identity.v1.IdentityService/FindByEmail` in `identity-link`.
- Do not call `identity-link` on the hot path (permission checks, member lists,
  role reads). It is used only for invitation create/accept.
- Service-to-service calls are trusted-network calls in v1. There is no mTLS
  or caller authentication yet; do not expose the port publicly.

### Multi-tenancy

- Organization is the hard tenant boundary.
- Every query that returns or mutates tenant data must be scoped by
  `organization_id`.
- Application-level checks are mandatory. The schema adds composite foreign
  keys as a safety net; do not rely on the schema alone.

### Roles and permissions model

- A user may have **multiple roles** inside one organization.
- Effective permissions = **union** of all permissions from every explicitly
  assigned role **plus** the organization's `@everyone` role.
- Roles have a hierarchy via integer `position` (higher number = higher rank).
  `@everyone` is always position `0`; the generated `Owner` role is position
  `1000000`.
- A user may only act on roles/members that are **strictly below** their own
  highest position:
  - assign / remove roles
  - edit / delete roles
  - reorder roles
  - suspend / remove members
  - create invitations with roles
- A user can never grant a permission they do not hold themselves.
- The `*` permission code is reserved for the bootstrap `Owner` role. It is
  never assignable through role or invitation APIs.

## 3. Final Data Model

```sql
organization (
  organization_id UUID PK,
  name, slug, status, created_at, updated_at
)

organization_member (
  organization_id, internal_id,          -- PK
  status, joined_at, invited_by, created_at, updated_at
)

role (
  role_id UUID PK,
  organization_id,
  name,
  position INT,                          -- unique per org; 0 = @everyone
  is_everyone BOOL,
  is_default BOOL,
  color, hoist, mentionable,
  created_at, updated_at
)

permission (                              -- global catalogue
  permission_id UUID PK,
  code TEXT UNIQUE,
  description TEXT
)

role_permission (
  role_id, permission_id                 -- PK
)

user_role (
  organization_id, internal_id, role_id, -- PK
  assigned_at, assigned_by
)

organization_invitation (
  invitation_id UUID PK,
  organization_id,
  email_hash BYTEA,                      -- HMAC, never returned
  invited_internal_id UUID NULL,         -- set when identity-link already knows the email
  invited_by, token_hash BYTEA UNIQUE,
  status, expires_at, accepted_at, created_at
)

organization_invitation_role (
  organization_id, invitation_id, role_id
)
```

Tenant-safety constraints that must remain in every migration:

- `role` has `UNIQUE (organization_id, role_id)`.
- `role` has `CONSTRAINT role_organization_position_unique UNIQUE
  (organization_id, position) DEFERRABLE INITIALLY IMMEDIATE`. The deferral is
  required so `ReorderRoles` can swap positions inside one transaction.
- `role` has a partial unique index on `(organization_id)` where
  `is_everyone = true`.
- `user_role` references `organization_member (organization_id, internal_id)`
  and `role (organization_id, role_id)`.
- `organization_invitation_role` references
  `organization_invitation (organization_id, invitation_id)` and
  `role (organization_id, role_id)`.

## 4. Core gRPC Surface

Proto: `api/proto/membership/v1/membership.proto`
Package: `membership.v1`
Go package: `github.com/JiffyCRM/membership/api/membership/v1`

```protobuf
service MembershipService {
  // Organizations
  rpc CreateOrganization(...) returns (Organization);
  rpc GetOrganization(...) returns (Organization);
  rpc UpdateOrganization(...) returns (Organization);
  rpc ListMyOrganizations(...) returns (ListOrganizationsResponse);

  // Membership
  rpc ListMembers(...) returns (ListMembersResponse);
  rpc GetMember(...) returns (Member);
  rpc RemoveMember(...) returns (google.protobuf.Empty);
  rpc UpdateMemberStatus(...) returns (Member);

  // Roles
  rpc CreateRole(...) returns (Role);
  rpc UpdateRole(...) returns (Role);
  rpc DeleteRole(...) returns (google.protobuf.Empty);
  rpc ListRoles(...) returns (ListRolesResponse);
  rpc ReorderRoles(...) returns (ListRolesResponse);

  // Role assignment
  rpc AssignRoles(...) returns (Member);
  rpc RemoveRoles(...) returns (Member);

  // Authorization hot path
  rpc ListPermissions(...) returns (ListPermissionsResponse);
  rpc GetEffectivePermissions(...) returns (EffectivePermissions);
  rpc CheckPermission(...) returns (CheckPermissionResponse);
  rpc CheckPermissions(...) returns (CheckPermissionsResponse);

  // Invitations
  rpc CreateInvitation(...) returns (CreateInvitationResponse);
  rpc AcceptInvitation(...) returns (Member);
  rpc ListInvitations(...) returns (ListInvitationsResponse);
  rpc RevokeInvitation(...) returns (google.protobuf.Empty);
}
```

### Permission catalogue (v1)

| Code | Meaning |
| --- | --- |
| `*` | Reserved wildcard, bootstrap `Owner` only |
| `org.organization.read` | View organization settings |
| `org.organization.update` | Edit name, slug, status |
| `org.members.read` | View members and their roles |
| `org.members.manage` | Suspend, reactivate, remove members |
| `org.roles.read` | View roles and the permission catalogue |
| `org.roles.manage` | Create, edit, reorder, delete roles below your highest role |
| `org.roles.assign` | Assign/remove roles below your highest role |
| `org.invitations.read` | View invitations |
| `org.invitations.manage` | Create and revoke invitations |
| `entity.definition.create` | Create entity definitions |
| `entity.definition.read` | View entity definitions |
| `entity.definition.update` | Edit entity definitions |
| `entity.definition.delete` | Delete entity definitions |
| `entity.field.create` | Create field definitions |
| `entity.field.read` | View field definitions |
| `entity.field.update` | Edit field definitions |
| `entity.field.delete` | Delete field definitions |
| `email.mailbox.read` | View connected mailboxes |
| `email.mailbox.manage` | Connect, disconnect, and manage mailbox settings |
| `email.message.read` | Read ordinary email messages |
| `email.message.send` | Send emails from CRM |
| `email.tag.manage` | Create, update, and delete email tags |
| `email.association.manage` | Create and remove email-to-CRM-record associations |
| `email.sensitivity.manage` | Manage message sensitivity and sensitive email addresses |
| `email.sensitive.read` | Read sensitive emails, subject to all other access restrictions |
| `log.read` | View the organization audit log |

`@everyone` is seeded with the read permissions:
`org.organization.read`, `org.members.read`, `org.roles.read`.

Email permissions are not seeded to `@everyone` by default. The `Owner` role
needs no change because it holds `*`.

The `log.read` permission is likewise not seeded to `@everyone` by default;
the `Owner` role needs no change because its reserved `*` expands to it at
read time. Like every other code, `log.read` is granted to custom roles only
through the normal role-assignment APIs, never through `*` assignment.

When a new permission code is added:

1. Add it to the permission seed migration.
2. Document it here and in `docs/api.md`.
3. Decide which `@everyone` / default roles receive it.
4. The `Owner` role needs no change because it holds `*`.

## 5. Design Notes

### Bootstrap on `CreateOrganization`

One transaction:

1. Insert `organization`.
2. Create `@everyone` (position `0`, `is_everyone = true`) with read
   permissions.
3. Create `Owner` (position `1000000`) with the `*` permission.
4. Add the creating user as an `active` member.
5. Assign the `Owner` role to the creator.

If any step fails, no organization is created.

### Permission calculation

```sql
WITH held AS (
  SELECT p.code
  FROM user_role ur
  JOIN role_permission rp ON rp.role_id = ur.role_id
  JOIN permission p ON p.permission_id = rp.permission_id
  WHERE ur.organization_id = $1 AND ur.internal_id = $2

  UNION

  SELECT p.code
  FROM role r
  JOIN role_permission rp ON rp.role_id = r.role_id
  JOIN permission p ON p.permission_id = rp.permission_id
  WHERE r.organization_id = $1 AND r.is_everyone
)
SELECT DISTINCT p.code
FROM permission p
JOIN organization_member m
  ON m.organization_id = $1 AND m.internal_id = $2 AND m.status = 'active'
WHERE p.code <> '*'
  AND (p.code IN (SELECT code FROM held)
       OR EXISTS (SELECT 1 FROM held WHERE code = '*'))
ORDER BY p.code;
```

Notes:

- Inactive members have no effective permissions.
- The `*` wildcard is expanded to all concrete codes at read time, so adding a
  new permission automatically grants it to the Owner role.
- Effective permissions are cached per `(organization_id, internal_id)` for a
  short TTL and invalidated organization-wide on authorization-relevant
  mutations. The cache is process-local; other replicas may serve stale values
  until their TTL expires. Do not add a shared cache without an invalidation
  strategy.

### Current user extraction

- `auth.UnaryServerInterceptor` reads `x-user-id` from incoming metadata.
- Missing or malformed metadata → `Unauthenticated`.
- The health service is exempt.
- Helpers:
  - `auth.UserIDFromContext(ctx) (uuid.UUID, bool)`
  - `auth.MustUserIDFromContext(ctx) uuid.UUID` (handlers should use the
    checked variant)
- The UI/BFF is responsible for setting the metadata from the session.

### Hierarchy checks

Let `actorHighest` be the maximum position among the caller's explicitly
assigned roles (not including `@everyone`). The following must hold:

- Role create: new role position must be `>= 1` and `< actorHighest`.
- Role update/delete: `role.position < actorHighest`.
- Reorder: every reordered role must be `< actorHighest`; the list must contain
  every role below `actorHighest`, ordered lowest → highest.
- Assign/remove roles: every role must be `< actorHighest`, and the target
  member's highest position must be `< actorHighest`.
- Remove/suspend member: target member's highest position must be
  `< actorHighest`.
- Invitation roles: every role must be `< actorHighest`.
- `@everyone` cannot be deleted or reordered.
- The `Owner` role at position `1000000` is naturally protected: nobody has a
  higher position.

Equal positions are never sufficient. A user cannot modify themselves through
these paths because their own highest position equals the target's.

### Role position assignment

- `@everyone` = `0`.
- `Owner` = `1000000`.
- Custom roles occupy available positions `1..999999`.
- `CreateRole` without a position uses the lowest free position above
  @everyone.
- `ReorderRoles` rewrites positions to `1..N` for the roles the caller can
  manage. It validates that the supplied list is exactly the set of roles
  below the caller’s highest position. The position unique constraint is
  deferrable and is deferred for that transaction.

### Invitations

- `CreateInvitation`:
  1. Validates email locally.
  2. Calls `identity-link.FindByEmail`. `NotFound` means the invitee has no
     account yet; that is allowed.
  3. Stores `email_hash` (HMAC with `INVITATION_HMAC_SECRET`), a random
     token hash, expiry, inviter, and role rows.
  4. Returns the plaintext token **once** in `CreateInvitationResponse`.
- `AcceptInvitation`:
  1. Resolves the invitation by token hash.
  2. Rejects non-`pending` or expired invitations.
  3. If `invited_internal_id` is set, the caller must match it.
  4. Otherwise the caller must supply the invited email; the service compares
     its HMAC and confirms with `identity-link.FindByEmail` that the email
     belongs to the caller.
  5. Creates the membership and assigns the invitation roles in one
     transaction, then marks the invitation accepted.
- Expired pending invitations are marked `expired` lazily before creating a new
  invitation for the same organization + email hash.
- Invitation tokens are high-entropy secrets; store only their SHA-256 digest.
  Never log the plaintext token.
- The service does not send emails. The UI/notification layer owns delivery.

### Organization and member status

- Organization status: `active`, `suspended`.
- Member status: `invited`, `active`, `suspended`.
- Invitation acceptance creates `active` members. The `invited` member status
  exists for future flows; v1 does not create pending member rows.
- Inactive members have no effective permissions and cannot use org APIs.
- Organization suspension is lifecycle metadata in v1; it does not cascade to
  permission checks yet. Revisit before billing/tenant enforcement.

### What stays out of this service

- User profile data (name, email, avatar) — only `internal_id` is stored.
- Session / JWT issuance.
- Custom org settings, branding, feature flags → future Tenant Config service.
- CRM entities (contacts, deals, pipelines, etc.).
- Audit logs, billing, seats, nested teams, soft-deleted organizations.

## 6. Cross-Service Rules and Read Permissions

### Repositories an agent may read

- `ui/` — read-only. Use it for the session contract (`session.user.id`) and
  gRPC client conventions. **Never write into `ui/`.**
- `overview/` — read-only. Use it for service catalog, ports, Compose layout,
  and architecture rules. **Never write into `overview/`.**
- `identity-link/` — read-only. Use it as the reference implementation and for
  the `FindByEmail` contract. **Never write into `identity-link/`.**
- `membership/` — this repository. All writes belong here.

Do not copy secrets, credentials, or generated files from other repositories
unless the file is a shared protocol contract that must be vendored (for
example `api/proto/identity/v1/identity.proto`).

### Cross-service data rules

- Never query another service's database, schema, or tables.
- Never import another service's `internal/` packages.
- The only permitted runtime call to `identity-link` is gRPC
  `IdentityService/FindByEmail` for invitation flows.
- Do not add calls to `contact-service`, `deal-service`, or `auth-service`
  until those services exist and the contract is agreed.
- Other services must call this service via gRPC; they must never read
  membership tables.
- Do not embed identity-link's email HMAC secret here. Invitation hashing uses
  its own `INVITATION_HMAC_SECRET`.

### Environment and ports

| Setting | Default | Notes |
| --- | --- | --- |
| `DATABASE_URL` | required | Dedicated `membership` database |
| `INVITATION_HMAC_SECRET` | required | At least 32 bytes |
| `IDENTITY_LINK_ADDR` | `localhost:50051` | gRPC address of identity-link |
| `LOG_ADDR` | `localhost:50056` | gRPC address of log (audit `AppendLog` after successful mutations) |
| `GRPC_PORT` | `50052` | This service's gRPC port |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

Local Compose maps Postgres to `127.0.0.1:5434`.

## 7. Rules for Agents

1. Never cross database boundaries.
2. Never store or return plaintext email, email hash, name, or avatar.
3. Always scope tenant data by `organization_id`.
4. Always enforce hierarchy and permission-subset rules on role/member/
   invitation mutations.
5. Use small, focused transactions for multi-row writes.
6. Use UUIDs for all primary keys (`uuid.NewV7()` in Go).
7. Match the style and structure of `identity-link`: Go + gRPC + pgx +
   embedded SQL query files + embedded migrations + dedicated DB + focused docs.
8. Add new permission codes to the seed migration and document them.
9. Do not add REST endpoints. gRPC only.
10. Do not create a separate Role/Permission microservice.
11. Never inline SQL in production Go code. Add a named block to the relevant file under
    `internal/store/sql/` (or `internal/migrate/sql/`) and load it through
    `internal/sqlquery`.
12. Do not log request payloads or invitation tokens.
13. Generated proto files are committed; never edit them by hand.
14. Parameterize every SQL argument. No string interpolation of request data.
15. Run `gofmt`, `go vet ./...`, and `go test ./...` before claiming completion.
16. Keep files focused on one concern. Split large files by domain instead of
    growing a hand-written file past a few hundred lines.
17. Update this file when a hard constraint, invariant, or workflow changes.

## 8. Relationship to Existing Services

| Service | Relationship |
| --- | --- |
| `identity-link` | Source of `internal_id`. Called only for email → ID resolution during invitations. |
| `log` | Audit sink. Called with `AppendLog` after successful create-organization, remove-member, role mutations, and role assignments; best-effort/async, failures never fail the completed action. |
| `user` | Owns user profiles (name, avatar, soft delete). This service stores only `internal_id`. |
| `ui` | Calls this service server-side; forwards `x-user-id` from the JWT session. |
| `overview` | Owns the shared Compose stack and service catalog. |
| `contact-service` | Planned consumer of `CheckPermission` / `GetEffectivePermissions`. |
| `deal-service` | Planned consumer of `CheckPermission` / `GetEffectivePermissions`. |
| `auth-service` | Future; may issue richer internal tokens containing org + permissions. |

Consumers of the hot path should send `x-user-id` for the acting user and call
`CheckPermission` or `CheckPermissions`. They may alternatively present a
token that already contains permissions once `auth-service` exists.

## 9. Repository Layout

```text
AGENTS.md                                This file (source of truth)
api/proto/membership/v1/membership.proto Wire contract for this service
api/proto/identity/v1/identity.proto     Vendored identity-link client contract
api/membership/v1/                       Generated membership Go stubs
api/identity/v1/                         Generated identity Go stubs
cmd/server/                              gRPC server entrypoint
cmd/migrate/                             Migration entrypoint (up/down)
internal/auth/                           x-user-id interceptor and context helpers
internal/config/                         Environment loading and validation
internal/hash/                           Email normalization + HMAC, invitation tokens
internal/identitylink/                   identity-link FindByEmail client
internal/migrate/                        Embedded migration runner
internal/server/                         gRPC wiring, health loop, interceptors
internal/service/                        gRPC handlers, authorization, validation
internal/store/                          Store interface, models, pgx implementation
internal/store/sql/                      Embedded named SQL queries
internal/sqlquery/                       Embedded named-query loader
internal/migrate/sql/                    Embedded migration runner queries
migrations/                              SQL schema and seed data
scripts/generate.sh                      Proto generation
docs/                                    Complete service documentation
VERSION                                  Single source of the service version
```

## 10. Implementation Order

1. Repo scaffolding (Go, gRPC, pgx, migrate, Docker) — mirrors `identity-link`.
2. Database migrations for the schema above.
3. gRPC interceptor and context helpers for `x-user-id`.
4. Organization CRUD + bootstrap (`@everyone` + `Owner`).
5. Membership + `user_role`.
6. Role CRUD + hierarchy enforcement + `ReorderRoles`.
7. Permission catalogue + `role_permission`.
8. `GetEffectivePermissions` / `CheckPermission` / `CheckPermissions`.
9. Invitations + identity-link integration.
10. Tests (unit + integration with testcontainers).
11. Documentation.

## 11. Definition of Done (v1)

Implementation status: v1 is implemented in this repository at `VERSION 0.1.0`.
`make test` covers unit and Postgres integration behavior.

- [x] Create an organization and the creator becomes Owner.
- [x] List organizations for the current user.
- [x] Assign multiple roles to a member.
- [x] Effective permissions are the union of all assigned roles + `@everyone`.
- [x] Hierarchy rules prevent lower roles from managing higher ones.
- [x] `CheckPermission` works and is scoped to an organization.
- [x] No plaintext email or name is stored in this database.
- [x] Service has its own database and never touches others.
- [x] All public API is gRPC.
- [ ] Metrics/tracing/audit log (explicitly out of scope for v1).

## 12. Verification Commands

```bash
make generate          # regenerate proto stubs
make migrate           # apply migrations using DATABASE_URL
make test              # unit + integration tests
make run               # run the gRPC server
go vet ./...
```

Integration tests use `testcontainers-go` with `postgres:16-alpine` and skip
when Docker is unavailable. Set `TEST_DATABASE_URL` to run against a disposable
existing database instead.
