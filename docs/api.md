# API Reference

## Transport

- Protocol: gRPC over HTTP/2
- Proto package: `membership.v1`
- Proto file: `api/proto/membership/v1/membership.proto`
- Go package: `github.com/JiffyCRM/membership/api/membership/v1`
- Default port: `50052` (`GRPC_PORT`)
- Reflection: enabled
- Health: standard `grpc.health.v1.Health`, empty service name
- Plaintext transport in v1; TLS/mTLS is not implemented

## Authentication metadata

Every RPC except the health service requires:

```text
x-user-id: <internal_id UUID>
```

The value is the internal user ID from `identity-link`, stored by the UI in
`session.user.id`. A server interceptor validates the UUID. Missing, empty,
duplicate, or malformed values return `Unauthenticated`.

The service trusts the caller network. It does not verify a signature, token,
or claim set in v1.

## Common conventions

All RPCs are unary. All timestamps are `google.protobuf.Timestamp` UTC values.

### Normalization and validation

| Field | Rules |
| --- | --- |
| `organization_id`, `internal_id`, `role_id`, `invitation_id` | Valid non-nil UUID |
| organization `name` | Trimmed, 1–100 chars, no control chars |
| role `name` | Trimmed, 1–64 chars, no control chars |
| `slug` | Trimmed, lowercased, 0–64 chars, `^[a-z0-9]+(?:-[a-z0-9]+)*$`; empty clears |
| `color` | Trimmed, lowercased, empty or `#rrggbb` |
| `status` (organization, member) | `active`, `suspended` |
| invitation `status_filter` | `pending`, `accepted`, `revoked`, `expired` |
| `permissions` | Trimmed codes matching `^[a-z0-9_]+(?:\.[a-z0-9_]+)+$`; deduplicated; `*` rejected |
| `email` | Trimmed, lowercased, at most 320 bytes, exactly one `@`, no whitespace |
| invitation token | URL-safe base64 of 32 random bytes |

Invalid inputs return `InvalidArgument`. The service never echoes invitation
tokens or email hashes.

### gRPC status codes

| Code | Meaning |
| --- | --- |
| `OK` | Success |
| `InvalidArgument` | Failed validation or malformed UUID |
| `Unauthenticated` | Missing/invalid `x-user-id` |
| `PermissionDenied` | Not a member, inactive, missing permission, or hierarchy violation |
| `NotFound` | Organization, member, role, invitation, or token target not found |
| `AlreadyExists` | Duplicate slug/role name, existing member, or pending invitation |
| `FailedPrecondition` | Invitation expired/non-pending, or no free role position |
| `Aborted` | Concurrent modification conflict; retry |
| `Unavailable` | identity-link is unavailable |
| `Internal` | Unexpected failure; details are logged, not returned |

## Messages

### Organization

| Field | Type | Notes |
| --- | --- | --- |
| `organization_id` | string | UUID |
| `name` | string | Display name |
| `slug` | string | Optional, unique case-insensitively |
| `status` | string | `active` or `suspended` |
| `created_at`, `updated_at` | Timestamp | |

### Role

| Field | Type | Notes |
| --- | --- | --- |
| `role_id` | string | UUID |
| `organization_id` | string | UUID |
| `name` | string | Unique case-insensitively per org |
| `position` | int32 | `0` = `@everyone`, `1000000` = `Owner` |
| `is_everyone` | bool | Exactly one per organization |
| `is_default` | bool | Reserved for future default-role flows |
| `color` | string | `#rrggbb` or empty |
| `hoist`, `mentionable` | bool | Display hints |
| `permissions` | repeated string | Permission codes; `*` appears only on `Owner` |
| `created_at`, `updated_at` | Timestamp | |

### Member

| Field | Type | Notes |
| --- | --- | --- |
| `organization_id` | string | UUID |
| `internal_id` | string | UUID |
| `status` | string | `invited`, `active`, `suspended` |
| `joined_at` | Timestamp | May be empty |
| `roles` | repeated Role | Explicitly assigned roles; `@everyone` is implicit |
| `highest_position` | int32 | Highest explicit role position |
| `created_at`, `updated_at` | Timestamp | |

### Permission

| Field | Type | Notes |
| --- | --- | --- |
| `permission_id` | string | UUID |
| `code` | string | For example `org.members.manage` |
| `description` | string | Human-readable |

The `*` wildcard is hidden from `ListPermissions` because it is not assignable.

The entity service permission codes are registered in this catalogue:

| Code | Meaning |
| --- | --- |
| `entity.definition.create` | Create entity definitions |
| `entity.definition.read` | View entity definitions |
| `entity.definition.update` | Edit entity definitions |
| `entity.definition.delete` | Delete entity definitions |
| `entity.field.create` | Create field definitions |
| `entity.field.read` | View field definitions |
| `entity.field.update` | Edit field definitions |
| `entity.field.delete` | Delete field definitions |

The email service permission codes are registered in this catalogue:

| Code | Meaning |
| --- | --- |
| `email.mailbox.read` | View connected mailboxes |
| `email.mailbox.manage` | Connect, disconnect, and manage mailbox settings |
| `email.message.read` | Read ordinary email messages |
| `email.message.send` | Send emails from CRM |
| `email.tag.manage` | Create, update, and delete email tags |
| `email.association.manage` | Create and remove email-to-CRM-record associations |
| `email.sensitivity.manage` | Manage message sensitivity and sensitive email addresses |
| `email.sensitive.read` | Read sensitive emails, subject to all other access restrictions |

Email permissions are not seeded to `@everyone` by default.

### Invitation

| Field | Type | Notes |
| --- | --- | --- |
| `invitation_id` | string | UUID |
| `organization_id` | string | UUID |
| `invited_internal_id` | string | Empty when the email has no identity yet |
| `roles` | repeated Role | Roles that will be assigned on acceptance |
| `status` | string | `pending`, `accepted`, `revoked`, `expired` |
| `invited_by` | string | Internal user UUID |
| `expires_at` | Timestamp | |
| `created_at`, `accepted_at` | Timestamp | `accepted_at` is empty until accepted |

No email or email hash field exists in the proto.

---

## Organizations

### CreateOrganization

Request: `name`, optional `slug`.

Response: `Organization`.

Behavior:

- Any authenticated user may create an organization.
- Atomically creates `@everyone`, `Owner`, the creator membership, and the
  owner role assignment.
- Duplicate slug returns `AlreadyExists`.

```bash
grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "name": "Acme",
  "slug": "acme"
}' localhost:50052 membership.v1.MembershipService/CreateOrganization
```

### GetOrganization

Request: `organization_id`.

Response: `Organization`.

Requires an active membership and `org.organization.read`.

### UpdateOrganization

Request: `organization_id`, optional `name`, optional `slug`, optional
`status`. At least one field is required. A present empty `slug` clears it.

Requires `org.organization.update`.

### ListMyOrganizations

Request: empty.

Returns organizations where the caller has an `active` membership, ordered by
creation time.

---

## Membership

### ListMembers

Request: `organization_id`, optional `status_filter`
(`invited`, `active`, `suspended`).

Requires `org.members.read`. Returns all matching members with their explicit
roles.

### GetMember

Request: `organization_id`, `internal_id`.

Requires `org.members.read`.

### RemoveMember

Request: `organization_id`, `internal_id`.

Requires `org.members.manage` and `target.highest_position <
caller.highest_position`. Deletes the membership and all its role assignments.
Members cannot remove themselves through this RPC because equal positions are
rejected.

### UpdateMemberStatus

Request: `organization_id`, `internal_id`, `status` (`active` or `suspended`).

Requires `org.members.manage` and strict hierarchy. Setting `active` fills
`joined_at` if unset.

---

## Roles

### ListRoles

Request: `organization_id`.

Requires `org.roles.read`. Returns roles ordered by position ascending.

### CreateRole

Request:

| Field | Required | Notes |
| --- | --- | --- |
| `organization_id` | yes | |
| `name` | yes | Unique per org, case-insensitive |
| `position` | no | `1..actorHighest-1`; defaults to the lowest free slot above @everyone |
| `color` | no | `#rrggbb` |
| `hoist`, `mentionable` | no | Default false |
| `permissions` | no | Must be known codes held by the caller |

Requires `org.roles.manage`. The new role position must be strictly below the
caller's highest role. Permissions must be a subset of the caller's effective
permissions.

### UpdateRole

Request: `organization_id`, `role_id`, optional `name`, `color`, `hoist`,
`mentionable`, and optionally `permissions` with `replace_permissions = true`.

Requires `org.roles.manage`, strict hierarchy, and permission-subset on the new
permission set.

Special rules:

- `@everyone` cannot be renamed.
- `@everyone` permissions may be edited because its position is `0`.
- The `Owner` role cannot be edited by its own holders (equal positions).

### DeleteRole

Request: `organization_id`, `role_id`.

Requires `org.roles.manage` and strict hierarchy. `@everyone` cannot be deleted.
Deleting a role cascades `role_permission`, `user_role`, and invitation-role
rows.

### ReorderRoles

Request: `organization_id`, `role_ids` ordered **lowest first**.

Requires `org.roles.manage`. The list must contain exactly every role strictly
below the caller's highest role, excluding `@everyone`, without duplicates.
Positions are rewritten to `1..N`.

---

## Role assignment

### AssignRoles

Request: `organization_id`, `internal_id`, `role_ids`.

Requires `org.roles.assign`. Additional checks:

- Target member's highest position must be below the caller's.
- Every role must exist in the organization, must not be `@everyone`, must be
  below the caller's highest position, and its permissions must be a subset of
  the caller's effective permissions.

Assignments are additive and idempotent.

### RemoveRoles

Request: `organization_id`, `internal_id`, `role_ids`.

Requires `org.roles.assign`, target hierarchy, and every role below the caller.
Removal is idempotent.

The last `Owner` cannot be removed by anyone: peer owners have equal positions,
and no role is above position `1000000`.

---

## Permissions

### ListPermissions

Request: `organization_id`.

Requires `org.roles.read`. Returns the assignable permission catalogue, ordered
by code. The `*` wildcard is excluded.

### GetEffectivePermissions

Request: `organization_id`, optional `internal_id` (defaults to the caller).

Returns the expanded concrete permission codes for the target. Inactive or
non-members receive an empty list. The optional target is intended for trusted
service-to-service use.

### CheckPermission

Request: `organization_id`, `permission`, optional `internal_id`.

Response: `allowed`, `permission`.

This is the hot path. It uses the effective-permission cache. Unknown
well-formed codes return `allowed = false`; malformed codes and `*` return
`InvalidArgument`.

```bash
grpcurl -plaintext -H "x-user-id: ${USER_ID}" -d '{
  "organization_id": "<organization-id>",
  "permission": "org.members.manage"
}' localhost:50052 membership.v1.MembershipService/CheckPermission
```

### CheckPermissions

Request: `organization_id`, `permissions`, optional `internal_id`.

Response:

- `allowed` — true only when every code is held.
- `missing_permissions` — sorted list of codes not held.
- `results` — map of code → bool.

Malformed codes return `InvalidArgument`. Unknown well-formed codes are reported
as `false`.

---

## Invitations

### CreateInvitation

Request:

| Field | Required | Notes |
| --- | --- | --- |
| `organization_id` | yes | |
| `email` | yes | Transient; only an HMAC digest is stored |
| `role_ids` | no | Each role must be manageable by the caller |
| `expires_in_hours` | no | `0` = 168 (7 days); max 720 |

Requires `org.invitations.manage`. The service calls
`identity-link.FindByEmail`:

- Existing identity → `invited_internal_id` is stored.
- `NotFound` → invitation proceeds for an email with no account yet.
- identity-link unavailable → `Unavailable`.

If the resolved identity is already a member, returns `AlreadyExists`. A
pending invitation for the same organization + email hash also returns
`AlreadyExists`.

Response: `invitation` plus a plaintext `token`. The token is returned exactly
once and is never stored in plaintext.

### AcceptInvitation

Request: `token`, optional `email`.

Behavior:

1. Reject invalid, unknown, non-pending, or expired invitations.
2. If `invited_internal_id` is set, the caller must match it.
3. Otherwise `email` is required; its HMAC must match the invitation and
   `identity-link.FindByEmail` must resolve to the caller.
4. Creates the active membership, assigns invitation roles, and marks the
   invitation accepted in one transaction.

The RPC requires only a valid `x-user-id`; the caller does not need to be a
member yet. Accepting an invitation for an existing member returns
`AlreadyExists`.

### ListInvitations

Request: `organization_id`, optional `status_filter`.

Requires `org.invitations.read`. Pending invitations past `expires_at` are
reported as `expired` without a background worker.

### RevokeInvitation

Request: `organization_id`, `invitation_id`.

Requires `org.invitations.manage`. Only pending invitations can be revoked.

---

## Hot-path integration guidance

Other services should:

1. Pass the acting user's `internal_id` as `x-user-id`.
2. Call `CheckPermission` or `CheckPermissions` before tenant mutations.
3. Never cache authorization decisions indefinitely; this service may change
   them at any time.
4. Always include `organization_id` on downstream records.

Once `auth-service` exists, it may issue internal tokens carrying organization
and permission claims, reducing hot-path calls. The contract here remains the
source of truth for membership and roles.

## Internal Package Structure

### Domain Layer (`internal/domain/`)

Business logic is organized into domain packages, each containing standalone
functions that operate on `store.Store` without gRPC dependencies:

| Package | Responsibility |
| --- | --- |
| `domain` | Error types (`DomainError`), permission cache |
| `domain/organization` | Organization CRUD, member/role access control |
| `domain/permission` | Permission checking, effective permissions |
| `domain/invitation` | Invitation management |
| `domain/member` | Member management (list, get, remove, update status) |
| `domain/role` | Role management (create, update, delete, list) |
| `domain/llm` | LLM provider key management (BYOK) |
| `domain/mcp` | Model Context Protocol tool definitions |

Domain functions are called by gRPC handlers in `internal/service/`.

### Service Layer (`internal/service/`)

gRPC handlers that extract user identity from metadata, call domain functions,
and map store results to proto messages. Each handler:

1. Extracts `x-user-id` from context (via `auth` package)
2. Parses and validates request fields
3. Calls domain function(s)
4. Maps store/domain types to proto messages
5. Maps domain errors to gRPC status codes
