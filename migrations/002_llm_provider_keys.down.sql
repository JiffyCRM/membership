-- Rollback LLM Provider Keys

-- Remove permission grants
DELETE FROM role_permission 
WHERE permission_id IN (
    SELECT permission_id FROM permission 
    WHERE code IN ('org.llm_keys.manage', 'org.llm_keys.read', 'org.agents.execute')
);

-- Remove permissions
DELETE FROM permission 
WHERE code IN ('org.llm_keys.manage', 'org.llm_keys.read', 'org.agents.execute');

-- Drop tables
DROP TABLE IF EXISTS llm_key_member_wrappers;
DROP TABLE IF EXISTS llm_provider_keys;