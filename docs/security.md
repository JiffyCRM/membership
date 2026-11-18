# Security

## Threat model

`membership` runs on a trusted internal network in v1. The primary
threats considered are:

- Cross-tenant data access
- Privilege escalation through role creation or assignment
- Hierarchy bypass (managing peers or superiors)
- PII leakage through the database or API
- Invitation token theft or replay
- Email enumeration via invitation APIs
- Accidental cross-service database access

TLS, mTLS, caller authentication, and per-caller authorization are **not**
implemented. A network attacker who can reach the gRPC port can forge
`x-user-id`. Do not expose the port outside the Compose network or a trusted
service mesh.

## Trust boundaries

| Boundary | Trust level | Rule |
| --- | --- | --- |
| UI → membership | Trusted network | UI must set `x-user-id` from the session |
| Other services → membership | Trusted network | Callers must not fabricate actions for users |
| membership → identity-link | Trusted network | Only `FindByEmail` |
| membership → its database | Private | Dedicated DB, service-owned role |

The browser never talks to this service.

## PII handling

Stored:

- `internal_id` UUID
- Invitation email HMAC digest
- Invitation token SHA-256 digest
- Role, organization, and membership metadata

Never stored:

- Plaintext email
- Name, avatar, or provider profile
- Email local part, domain, or verification state
- Plaintext invitation token

Responses never include email data or token digests. The only exception is the
plaintext invitation token returned once by `CreateInvitation`.

The invitation email hash is a keyed digest. A database leak alone cannot
dictionary-attack it without `INVITATION_HMAC_SECRET`.

## Secrets

| Secret | Purpose | Requirements |
| --- | --- | --- |
| `INVITATION_HMAC_SECRET` | Invitation email hashing | At least 32 bytes; stable; never logged |
| `DATABASE_URL` | Database credentials | Never logged; least-privilege role |
| `IDENTITY_LINK_ADDR` | Service address | Not secret |

Do not reuse `identity-link`'s `EMAIL_HMAC_SECRET`. Rotating the invitation
secret invalidates pending invitation matching; there is no multi-key support
in v1.

## Invitation tokens

- 32 random bytes from `crypto/rand`.
- URL-safe base64.
- Stored as SHA-256 digest only.
- Returned exactly once in `CreateInvitationResponse`.
- Never logged, never included in `ListInvitations`.
- Validation rejects malformed base64 or wrong decoded length.
- Acceptance requires `pending` status and an unexpired timestamp.
- If the invited internal ID is known, the caller must match it. Otherwise the
  caller must prove the email via HMAC comparison and identity-link resolution.

Token theft alone does not grant access unless the attacker can also act as the
invited internal user (when known) or control the email identity (when unknown).

## Authorization invariants

These are security invariants, not suggestions:

1. **Tenant scope** — every tenant query is filtered by `organization_id` and
   composite foreign keys prevent cross-tenant role/member links.
2. **Active membership** — suspended members cannot use organization APIs and
   have no effective permissions.
3. **Permission gate** — management RPCs require a specific permission from the
   global catalogue.
4. **Strict hierarchy** — actors can only manage targets at a strictly lower
   position.
5. **Permission subset** — actors cannot create, edit, assign, or invite with a
   permission they do not hold.
6. **Wildcard reservation** — `*` is never assignable through an API.
7. **Owner protection** — the `Owner` role at position `1000000` cannot be
   edited, deleted, or assigned by any role at or below it, including another
   owner.
8. **No self-modification** — equal positions are rejected, so role and member
   management cannot target the caller.

Any new RPC that mutates roles, members, or invitations must apply all relevant
invariants.

## Role elevation risks

Without the permission-subset rule, a user with `org.roles.manage` could:

1. create a role with every permission,
2. assign it to themselves or an accomplice,
3. escalate to full organization control.

The service prevents this by rejecting any role permission the actor does not
already hold. The `*` wildcard is only held by `Owner` and is rejected by
validation.

## Cache security

Effective permissions are cached per `(organization_id, internal_id)` for 30
seconds. Invalidation happens on every authorization-relevant mutation in the
same process. Across replicas, a revoked permission can remain effective for up
to the TTL.

If a deployment requires immediate global revocation:

- reduce the TTL,
- add a shared cache with invalidation, or
- bypass the cache for sensitive operations.

Never cache authorization results in another service indefinitely.

## Transport security

v1 has none. Production requirements before external exposure:

- TLS or mTLS between services
- Caller authentication (service identity or signed internal tokens)
- Network policy restricting ingress to the UI/BFF and known services
- Disable or restrict gRPC reflection
- Rate limiting at the edge

## Logging

- Log method, status code, duration, and store errors.
- Never log request payloads.
- Never log invitation tokens or email values.
- Never log the HMAC secret or database URL.
- Internal errors are returned as a generic `Internal` message.

## Database security

- Dedicated database and role.
- Runtime role has DML only; no DDL.
- Migrations run under a separate owner role.
- Backups contain email HMACs; protect them like credential material.
- No cross-database queries or foreign keys to other services.

## Security checklist

Before deploying a change:

- [ ] No new plaintext PII column or response field.
- [ ] New query scoped by `organization_id`.
- [ ] New mutation enforces hierarchy and permission subset where relevant.
- [ ] New permission code documented and seeded.
- [ ] New token or secret has sufficient entropy and is not logged.
- [ ] Runtime error messages do not leak internal details.
- [ ] Integration test covers cross-tenant rejection.
