-- name: organization_lock
SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0));

-- name: organization_create
INSERT INTO organization (organization_id, name, slug, status)
VALUES ($1, $2, NULLIF($3, ''), 'active')
RETURNING organization_id, name, slug, status, created_at, updated_at;

-- name: organization_get
SELECT organization_id, name, slug, status, created_at, updated_at
FROM organization
WHERE organization_id = $1;

-- name: organization_update
UPDATE organization
SET name = COALESCE($2, name),
    slug = CASE WHEN $3 THEN NULLIF($4, '') ELSE slug END,
    status = COALESCE($5, status),
    updated_at = now()
WHERE organization_id = $1
RETURNING organization_id, name, slug, status, created_at, updated_at;

-- name: organization_list_for_user
SELECT o.organization_id, o.name, o.slug, o.status, o.created_at, o.updated_at
FROM organization o
JOIN organization_member m
  ON m.organization_id = o.organization_id
 AND m.internal_id = $1
 AND m.status = 'active'
ORDER BY o.created_at, o.organization_id;
