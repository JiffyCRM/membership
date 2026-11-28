-- name: llm_key_create
INSERT INTO llm_provider_keys (
    key_id, organization_id, created_by, name, provider, model,
    encrypted_key, org_wrapped_dek, key_hash
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING key_id, organization_id, created_by, name, provider, model,
    encrypted_key, org_wrapped_dek, key_hash, active, last_used_at, created_at, updated_at;

-- name: llm_key_get
SELECT key_id, organization_id, created_by, name, provider, model,
    encrypted_key, org_wrapped_dek, key_hash, active, last_used_at, created_at, updated_at
FROM llm_provider_keys
WHERE key_id = $1 AND organization_id = $2;

-- name: llm_key_list
SELECT key_id, organization_id, created_by, name, provider, model,
    encrypted_key, org_wrapped_dek, key_hash, active, last_used_at, created_at, updated_at
FROM llm_provider_keys
WHERE organization_id = $1 AND ($2 OR active)
ORDER BY created_at DESC;

-- name: llm_key_delete
DELETE FROM llm_provider_keys
WHERE key_id = $1 AND organization_id = $2;

-- name: llm_key_update_last_used
UPDATE llm_provider_keys
SET last_used_at = now(), updated_at = now()
WHERE key_id = $1;

-- name: member_wrapper_get
SELECT key_id, member_id, wrapped_dek, kek_derivation, created_at, last_used_at
FROM llm_key_member_wrappers
WHERE key_id = $1 AND member_id = $2;

-- name: member_wrapper_create
INSERT INTO llm_key_member_wrappers (key_id, member_id, wrapped_dek, kek_derivation)
VALUES ($1, $2, $3, $4)
RETURNING key_id, member_id, wrapped_dek, kek_derivation, created_at, last_used_at;

-- name: member_wrapper_update_last_used
UPDATE llm_key_member_wrappers
SET last_used_at = now()
WHERE key_id = $1 AND member_id = $2;