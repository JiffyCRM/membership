-- LLM Provider Keys (Organization-level, BYOK)
-- Encrypted client-side; backend never sees plaintext

CREATE TABLE llm_provider_keys (
    key_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    created_by UUID NOT NULL,
    name TEXT NOT NULL,
    provider TEXT NOT NULL,
    model TEXT,
    encrypted_key BYTEA NOT NULL,
    org_wrapped_dek BYTEA NOT NULL,
    key_hash TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT true,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    CONSTRAINT unique_org_provider_name UNIQUE (organization_id, provider, name)
);

CREATE INDEX idx_llm_provider_keys_org_active ON llm_provider_keys(organization_id, active) WHERE active;

-- Per-Member Key Wrappers (created lazily on first agent task)
CREATE TABLE llm_key_member_wrappers (
    key_id UUID NOT NULL REFERENCES llm_provider_keys(key_id) ON DELETE CASCADE,
    member_id UUID NOT NULL,
    wrapped_dek BYTEA NOT NULL,
    kek_derivation JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    
    PRIMARY KEY (key_id, member_id)
);

-- Permission seeds for BYOK
INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'org.llm_keys.manage', 'Manage organization LLM provider keys'),
    (gen_random_uuid(), 'org.llm_keys.read', 'View organization LLM key metadata'),
    (gen_random_uuid(), 'org.agents.execute', 'Submit agent tasks using organization LLM keys');