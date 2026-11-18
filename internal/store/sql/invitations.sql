-- name: invitation_expire_for_email
UPDATE organization_invitation
SET status = 'expired'
WHERE organization_id = $1
  AND email_hash = $2
  AND status = 'pending'
  AND expires_at <= now();

-- name: invitation_create
INSERT INTO organization_invitation (
    invitation_id, organization_id, email_hash, invited_internal_id,
    invited_by, token_hash, status, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, 'pending', $7)
RETURNING invitation_id, organization_id, email_hash, invited_internal_id,
          invited_by, status, expires_at, accepted_at, created_at;

-- name: invitation_roles_create
INSERT INTO organization_invitation_role (organization_id, invitation_id, role_id)
SELECT $1, $2, id
FROM unnest($3::uuid[]) AS u(id)
ON CONFLICT DO NOTHING;

-- name: invitation_get_by_token_hash
SELECT invitation_id, organization_id, email_hash, invited_internal_id,
       invited_by, status, expires_at, accepted_at, created_at
FROM organization_invitation
WHERE token_hash = $1;

-- name: invitation_get_for_update
SELECT organization_id, invited_by, status, expires_at
FROM organization_invitation
WHERE invitation_id = $1
FOR UPDATE;

-- name: invitation_mark_expired
UPDATE organization_invitation
SET status = 'expired'
WHERE invitation_id = $1;

-- name: invitation_mark_accepted
UPDATE organization_invitation
SET status = 'accepted', accepted_at = now()
WHERE invitation_id = $1;

-- name: invitation_list
SELECT invitation_id, organization_id, email_hash, invited_internal_id,
       invited_by, effective_status, expires_at, accepted_at, created_at
FROM (
    SELECT invitation_id, organization_id, email_hash, invited_internal_id,
           invited_by, expires_at, accepted_at, created_at,
           CASE
               WHEN status = 'pending' AND expires_at <= now() THEN 'expired'
               ELSE status
           END AS effective_status
    FROM organization_invitation
    WHERE organization_id = $1
) invitations
WHERE ($2 = '' OR effective_status = $2)
ORDER BY created_at DESC, invitation_id;

-- name: invitation_revoke
UPDATE organization_invitation
SET status = 'revoked'
WHERE organization_id = $1 AND invitation_id = $2 AND status = 'pending';

-- name: invitation_status_get
SELECT status
FROM organization_invitation
WHERE organization_id = $1 AND invitation_id = $2;

-- name: invitation_roles_list
SELECT invitation_id, role_id
FROM organization_invitation_role
WHERE organization_id = $1 AND invitation_id = ANY($2);
