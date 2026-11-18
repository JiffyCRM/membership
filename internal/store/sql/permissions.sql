-- name: permissions_list
SELECT permission_id, code, description
FROM permission
WHERE code <> $1
ORDER BY code;

-- name: permission_codes_list
SELECT code
FROM permission
WHERE code <> $1
ORDER BY code;

-- name: effective_permissions
WITH member AS (
    SELECT 1
    FROM organization_member
    WHERE organization_id = $1 AND internal_id = $2 AND status = 'active'
),
held AS (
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
SELECT p.code
FROM permission p
WHERE EXISTS (SELECT 1 FROM member)
  AND p.code <> $3
  AND (
    p.code IN (SELECT code FROM held)
    OR EXISTS (SELECT 1 FROM held WHERE code = $3)
  )
ORDER BY p.code;
