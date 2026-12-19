-- name: role_create_everyone
INSERT INTO role (role_id, organization_id, name, position, is_everyone)
VALUES ($1, $2, '@everyone', $3, true);

-- name: role_create_owner
INSERT INTO role (role_id, organization_id, name, position)
VALUES ($1, $2, 'Owner', $3);

-- name: role_create
INSERT INTO role (role_id, organization_id, name, position, color, hoist, mentionable)
VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7)
RETURNING role_id, organization_id, name, position, is_everyone, is_default,
          color, hoist, mentionable, created_at, updated_at;

-- name: role_get
SELECT role_id, organization_id, name, position, is_everyone, is_default,
       color, hoist, mentionable, created_at, updated_at
FROM role
WHERE organization_id = $1 AND role_id = $2;

-- name: roles_get_by_ids
SELECT role_id, organization_id, name, position, is_everyone, is_default,
       color, hoist, mentionable, created_at, updated_at
FROM role
WHERE organization_id = $1 AND role_id = ANY($2)
ORDER BY position;

-- name: roles_list
SELECT role_id, organization_id, name, position, is_everyone, is_default,
       color, hoist, mentionable, created_at, updated_at
FROM role
WHERE organization_id = $1
ORDER BY position;

-- name: roles_for_member
SELECT r.role_id, r.organization_id, r.name, r.position, r.is_everyone, r.is_default,
       r.color, r.hoist, r.mentionable, r.created_at, r.updated_at
FROM user_role ur
JOIN role r
  ON r.role_id = ur.role_id
 AND r.organization_id = ur.organization_id
WHERE ur.organization_id = $1 AND ur.internal_id = $2
ORDER BY r.position;

-- name: role_update
UPDATE role
SET name = COALESCE($3, name),
    color = CASE WHEN $4 THEN NULLIF($5, '') ELSE color END,
    hoist = COALESCE($6, hoist),
    mentionable = COALESCE($7, mentionable),
    updated_at = now()
WHERE organization_id = $1 AND role_id = $2
RETURNING role_id, organization_id, name, position, is_everyone, is_default,
          color, hoist, mentionable, created_at, updated_at;

-- name: role_delete
DELETE FROM role
WHERE organization_id = $1 AND role_id = $2;

-- name: role_delete_permissions
DELETE FROM role_permission
WHERE role_id = $1;

-- name: role_list_manageable_ids
SELECT role_id
FROM role
WHERE organization_id = $1 AND position > $2 AND position < 1000000
ORDER BY position;

-- name: role_positions_occupied
SELECT position
FROM role
WHERE organization_id = $1 AND position > 0 AND position < $2;

-- name: role_position_defer_constraint
SET CONSTRAINTS role_organization_position_unique DEFERRED;

-- name: role_reorder
UPDATE role r
SET position = v.ord::int, updated_at = now()
FROM (
    SELECT id AS role_id, ord
    FROM unnest($2::uuid[]) WITH ORDINALITY AS u(id, ord)
) v
WHERE r.organization_id = $1 AND r.role_id = v.role_id;

-- name: roles_assignable_count
SELECT COUNT(*)
FROM role
WHERE organization_id = $1 AND role_id = ANY($2) AND is_everyone = false;

-- name: role_user_count
SELECT COUNT(*)
FROM role
WHERE organization_id = $1 AND position > 0 AND position < 1000000;

-- name: role_permissions_list
SELECT rp.role_id, p.code
FROM role_permission rp
JOIN permission p ON p.permission_id = rp.permission_id
JOIN role r ON r.role_id = rp.role_id
WHERE r.organization_id = $1 AND rp.role_id = ANY($2)
ORDER BY p.code;

-- name: role_permissions_insert
INSERT INTO role_permission (role_id, permission_id)
SELECT $1, permission_id
FROM permission
WHERE code = ANY($2);
