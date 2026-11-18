# Data Model

## Overview

`membership` owns one dedicated PostgreSQL database,
`membership`. It never reads or writes another service's tables.

```mermaid
erDiagram
    organization ||--o{ organization_member : "has"
    organization ||--o{ role : "defines"
    organization ||--o{ organization_invitation : "issues"
    role ||--o{ role_permission : "grants"
    permission ||--o{ role_permission : "granted by"
    organization_member ||--o{ user_role : "receives"
    role ||--o{ user_role : "assigned as"
    organization_invitation ||--o{ organization_invitation_role : "preselects"
    role ||--o{ organization_invitation_role : "preselected by"

    organization {
        uuid organization_id PK
        text name
        text slug
        text status
        timestamptz created_at
        timestamptz updated_at
    }

    organization_member {
        uuid organization_id PK
        uuid internal_id PK
        text status
        timestamptz joined_at
        uuid invited_by
        timestamptz created_at
        timestamptz updated_at
    }

    role {
        uuid role_id PK
        uuid organization_id
        text name
        int position
        bool is_everyone
        bool is_default
        text color
        bool hoist
        bool mentionable
        timestamptz created_at
        timestamptz updated_at
    }

    permission {
        uuid permission_id PK
        text code
        text description
    }

    role_permission {
        uuid role_id PK
        uuid permission_id PK
    }

    user_role {
        uuid organization_id PK
        uuid internal_id PK
        uuid role_id PK
        timestamptz assigned_at
        uuid assigned_by
    }

    organization_invitation {
        uuid invitation_id PK
        uuid organization_id
        bytea email_hash
        uuid invited_internal_id
        uuid invited_by
        bytea token_hash
        text status
        timestamptz expires_at
        timestamptz accepted_at
        timestamptz created_at
    }

    organization_invitation_role {
        uuid organization_id
        uuid invitation_id PK
        uuid role_id PK
    }
```

## Tables

### `organization`

```sql
CREATE TABLE organization (
    organization_id UUID PRIMARY KEY,
    name            TEXT NOT NULL,
    slug            TEXT,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'suspended')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX organization_slug_unique
    ON organization (lower(slug))
    WHERE slug IS NOT NULL;
```

| Constraint | Purpose |
| --- | --- |
| PK `organization_id` | Tenant identifier |
| Partial unique `lower(slug)` | Case-insensitive unique slug; NULL allowed |
| Status check | Only `active`, `suspended` |

Organization status is lifecycle metadata in v1. It does not currently gate
permission checks.

### `organization_member`

```sql
CREATE TABLE organization_member (
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    internal_id     UUID NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('invited', 'active', 'suspended')),
    joined_at       TIMESTAMPTZ,
    invited_by      UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, internal_id)
);

CREATE INDEX organization_member_internal_id_idx
    ON organization_member (internal_id);
```

- The composite PK prevents duplicate membership.
- `internal_id` is the `identity-link` user ID; no profile or email columns.
- `invited` exists for future flows; v1 acceptance creates `active` rows.

### `role`

```sql
CREATE TABLE role (
    role_id         UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    position        INTEGER NOT NULL CHECK (position BETWEEN 0 AND 1000000),
    is_everyone     BOOLEAN NOT NULL DEFAULT false,
    is_default      BOOLEAN NOT NULL DEFAULT false,
    color           TEXT,
    hoist           BOOLEAN NOT NULL DEFAULT false,
    mentionable     BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT role_organization_position_unique UNIQUE (organization_id, position)
        DEFERRABLE INITIALLY IMMEDIATE,
    UNIQUE (organization_id, role_id)
);

CREATE UNIQUE INDEX role_organization_name_unique
    ON role (organization_id, lower(name));

CREATE UNIQUE INDEX role_one_everyone_unique
    ON role (organization_id)
    WHERE is_everyone;
```

| Constraint | Purpose |
| --- | --- |
| Unique `(organization_id, position)` | One role per rank |
| `DEFERRABLE` | Allows in-place reorder within one transaction |
| Unique `(organization_id, lower(name))` | Case-insensitive role names |
| Partial unique `is_everyone` | Exactly one `@everyone` per org |
| Unique `(organization_id, role_id)` | Enables tenant-safe composite foreign keys |
| Position check | `0` through `1000000` |

`@everyone` is always position `0`; `Owner` is position `1000000`.

### `permission`

```sql
CREATE TABLE permission (
    permission_id UUID PRIMARY KEY,
    code          TEXT NOT NULL UNIQUE,
    description   TEXT NOT NULL DEFAULT ''
);
```

Global catalogue. Seeded by the initial migration. `*` is a reserved wildcard
held only by `Owner` and hidden from `ListPermissions`.

Seeded codes:

| Code | Description |
| --- | --- |
| `org.organization.read` | View the organization |
| `org.organization.update` | Edit name, slug, status |
| `org.members.read` | View members and roles |
| `org.members.manage` | Suspend, reactivate, remove members |
| `org.roles.read` | View roles and catalogue |
| `org.roles.manage` | Create, edit, reorder, delete roles |
| `org.roles.assign` | Assign and remove roles |
| `org.invitations.read` | View invitations |
| `org.invitations.manage` | Create and revoke invitations |
| `*` | Reserved: every permission |

`@everyone` is seeded with `organization.read`, `members.read`, `roles.read`.

### `role_permission`

```sql
CREATE TABLE role_permission (
    role_id       UUID NOT NULL REFERENCES role(role_id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permission(permission_id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE INDEX role_permission_permission_id_idx
    ON role_permission (permission_id);
```

The secondary index supports reverse permission lookups and the foreign-key
check when a permission row is removed.

### `user_role`

```sql
CREATE TABLE user_role (
    organization_id UUID NOT NULL,
    internal_id     UUID NOT NULL,
    role_id         UUID NOT NULL,
    assigned_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by     UUID,
    PRIMARY KEY (organization_id, internal_id, role_id),
    FOREIGN KEY (organization_id, internal_id)
        REFERENCES organization_member (organization_id, internal_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, role_id)
        REFERENCES role (organization_id, role_id) ON DELETE CASCADE
);

CREATE INDEX user_role_role_id_idx ON user_role (role_id);
```

The composite foreign keys are the tenant-isolation guarantee: a role from
another organization cannot be assigned, even by a direct SQL write.

`@everyone` is not stored in `user_role`; it is applied implicitly to every
member.

### `organization_invitation`

```sql
CREATE TABLE organization_invitation (
    invitation_id       UUID PRIMARY KEY,
    organization_id     UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    email_hash          BYTEA NOT NULL,
    invited_internal_id UUID,
    invited_by          UUID NOT NULL,
    token_hash          BYTEA NOT NULL UNIQUE,
    status              TEXT NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'accepted', 'revoked', 'expired')),
    expires_at          TIMESTAMPTZ NOT NULL,
    accepted_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, invitation_id)
);

CREATE UNIQUE INDEX organization_invitation_pending_email_unique
    ON organization_invitation (organization_id, email_hash)
    WHERE status = 'pending';

CREATE INDEX organization_invitation_org_status_idx
    ON organization_invitation (organization_id, status);
```

- `email_hash` is `HMAC-SHA256(INVITATION_HMAC_SECRET, normalized_email)`. No
  plaintext email column exists.
- `invited_internal_id` is set when `identity-link` already knows the email.
- `token_hash` is `SHA-256(plaintext_token)`.
- The partial unique index allows at most one pending invitation per email per
  organization. Expired pending rows are marked `expired` before a new insert.
- Composite unique `(organization_id, invitation_id)` enables tenant-safe
  foreign keys from the role join table.

### `organization_invitation_role`

```sql
CREATE TABLE organization_invitation_role (
    organization_id UUID NOT NULL,
    invitation_id   UUID NOT NULL,
    role_id         UUID NOT NULL,
    PRIMARY KEY (invitation_id, role_id),
    FOREIGN KEY (organization_id, invitation_id)
        REFERENCES organization_invitation (organization_id, invitation_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, role_id)
        REFERENCES role (organization_id, role_id) ON DELETE CASCADE
);

CREATE INDEX organization_invitation_role_role_id_idx
    ON organization_invitation_role (role_id);
```

The secondary index supports the foreign-key check and reverse lookup when a
role is deleted.

Preselected roles for an invitation. Deleting a role removes it from pending
invitations; acceptance then assigns the remaining rows.

### `schema_migrations`

Created by the migration runner:

```sql
CREATE TABLE schema_migrations (
    version    BIGINT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

## UUID strategy

All IDs are generated in Go with `uuid.NewV7()` with a UUIDv4 fallback. IDs are
time-sortable and require no database extension. They reveal approximate
creation time, which is acceptable for opaque application identifiers.

## Email hashing

1. Trim and lowercase the email.
2. Validate length, whitespace, and `@` structure.
3. Compute `HMAC-SHA256(INVITATION_HMAC_SECRET, normalized_email)`.
4. Store the raw 32-byte digest.
5. Discard plaintext with the request.

Consequences:

- The secret is required to match an invitation email later.
- Rotating the secret changes hashes for pending invitations. There is no
  multi-key verification in v1.
- The service never returns email data.

`INVITATION_HMAC_SECRET` is separate from `identity-link`'s
`EMAIL_HMAC_SECRET`; the two services do not share a hashing key.

## Transaction boundaries

| Operation | Transaction contents |
| --- | --- |
| `CreateOrganization` | organization + two roles + role permissions + member + owner assignment |
| `CreateRole` | advisory org lock + choose free position + role + permissions |
| `UpdateRole` | advisory org lock + role update + optional permission replacement |
| `DeleteRole` | advisory org lock + delete (cascades) |
| `ReorderRoles` | advisory org lock + deferrable position rewrite + read back |
| `AssignRoles` | advisory org lock + membership check + role org check + insert assignments |
| `RemoveRoles` | advisory org lock + membership check + delete assignments |
| `CreateInvitation` | advisory org lock + expire stale pending + insert invitation + role rows |
| `AcceptInvitation` | row lock on invitation + membership insert + role copies + status update |
| `RemoveMember` | single delete (cascades `user_role`) |
| `UpdateMemberStatus` | status update + read member roles |

Per-organization advisory locks serialize role and invitation mutations across
service instances.

## Migrations

Files are embedded into the binary:

```text
migrations/
├── embed.go
├── 001_init.up.sql
└── 001_init.down.sql
```

Names must match `NNN_name.up.sql` / `NNN_name.down.sql`. `cmd/migrate up`
acquires an advisory lock, creates `schema_migrations`, and applies pending
versions in ascending order, each in its own transaction. `down` rolls back only
the highest applied version.

The server never applies migrations at startup.

### Adding a migration

1. Create `migrations/002_<name>.up.sql` and `.down.sql`.
2. Keep statements transactional.
3. Test `up`, `down`, and `up` against a disposable database.
4. Update this document.
5. If adding a permission, update `internal/permission` and the seed logic.

## Data lifecycle

- No organization or user deletion RPC in v1.
- Removing a member deletes `organization_member` and cascades `user_role`.
- Deleting a role cascades role permissions, assignments, and invitation-role
  rows.
- Deleting an organization is only possible through direct SQL; cascades remove
  all tenant rows.
- Invitations are kept for audit visibility (`accepted`, `revoked`, `expired`).
- Backups contain email HMACs but no plaintext PII.

## Database privileges

Production should separate migration and runtime roles:

```sql
CREATE ROLE membership_owner LOGIN PASSWORD '...';
CREATE DATABASE membership OWNER membership_owner;

CREATE ROLE membership_app LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE membership TO membership_app;
GRANT USAGE ON SCHEMA public TO membership_app;
ALTER DEFAULT PRIVILEGES FOR ROLE membership_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO membership_app;
```

Run migrations as `membership_owner`; run the server as `membership_app`. The
runtime role needs no DDL rights and no access to other databases.

## Direct database access policy

Only `membership` may read or write these tables. Other services must
use the gRPC API. Do not build reports, joins, or foreign keys from another
service's database against these tables.
