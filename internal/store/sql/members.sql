-- name: member_create_owner
INSERT INTO organization_member (organization_id, internal_id, status, joined_at)
VALUES ($1, $2, 'active', now());

-- name: member_list
SELECT organization_id, internal_id, status, joined_at, invited_by, created_at, updated_at
FROM organization_member
WHERE organization_id = $1 AND ($2 = '' OR status = $2)
ORDER BY joined_at NULLS LAST, created_at, internal_id;

-- name: member_get
SELECT organization_id, internal_id, status, joined_at, invited_by, created_at, updated_at
FROM organization_member
WHERE organization_id = $1 AND internal_id = $2;

-- name: member_update_status
UPDATE organization_member
SET status = $3,
    joined_at = CASE WHEN $3 = 'active' THEN COALESCE(joined_at, now()) ELSE joined_at END,
    updated_at = now()
WHERE organization_id = $1 AND internal_id = $2
RETURNING organization_id, internal_id, status, joined_at, invited_by, created_at, updated_at;

-- name: member_touch
UPDATE organization_member
SET updated_at = now()
WHERE organization_id = $1 AND internal_id = $2;

-- name: member_delete
DELETE FROM organization_member
WHERE organization_id = $1 AND internal_id = $2;

-- name: member_is_active
SELECT EXISTS (
    SELECT 1
    FROM organization_member
    WHERE organization_id = $1 AND internal_id = $2 AND status = 'active'
);

-- name: member_exists
SELECT EXISTS (
    SELECT 1
    FROM organization_member
    WHERE organization_id = $1 AND internal_id = $2
);

-- name: member_insert_from_invitation
INSERT INTO organization_member (organization_id, internal_id, status, joined_at, invited_by)
VALUES ($1, $2, 'active', now(), $3)
ON CONFLICT DO NOTHING;

-- name: user_role_create_owner
INSERT INTO user_role (organization_id, internal_id, role_id, assigned_by)
VALUES ($1, $2, $3, $2);

-- name: user_role_list_for_organization
SELECT internal_id, role_id
FROM user_role
WHERE organization_id = $1
ORDER BY assigned_at, role_id;

-- name: user_role_assign
INSERT INTO user_role (organization_id, internal_id, role_id, assigned_by)
SELECT $1, $2, id, $3
FROM unnest($4::uuid[]) AS u(id)
ON CONFLICT DO NOTHING;

-- name: user_role_remove
DELETE FROM user_role
WHERE organization_id = $1 AND internal_id = $2 AND role_id = ANY($3);

-- name: user_role_insert_from_invitation
INSERT INTO user_role (organization_id, internal_id, role_id, assigned_by)
SELECT organization_id, $2, role_id, $3
FROM organization_invitation_role
WHERE invitation_id = $1
ON CONFLICT DO NOTHING;
