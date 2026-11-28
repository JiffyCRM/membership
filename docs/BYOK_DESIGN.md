# BYOK (Bring Your Own Key) - Organization-Level LLM Provider Keys

## Overview

Organization admins provide LLM provider API keys (Google, NVIDIA NIM, OpenAI, Anthropic). Keys are encrypted client-side so the backend never sees plaintext. Authorized organization members submit agent tasks that use these keys.

## Key Ownership Model

| Level | Who Manages | Who Uses |
|-------|-------------|----------|
| **Organization** | Admins/Owners (`org.llm_keys.manage`) | Members with `org.agents.execute` |
| **Key Scope** | One key per provider per org (configurable) | Shared across authorized members |

## Encryption: Multi-Recipient Envelope Encryption

### Key Hierarchy

```
LLM Provider API Key (plaintext, never stored)
    │
    ▼
DEK (Data Encryption Key) - 32 bytes, generated per LLM key
    │
    ├─► ENCRYPT(DEK, LLM_API_KEY) → encrypted_key (stored)
    │
    ├─► WRAP(Org_KEK, DEK) → org_wrapped_dek (stored, for admin recovery)
    │
    └─► For EACH authorized member:
            WRAP(Member_KEK, DEK) → member_wrapped_dek (stored)
```

### Client-Side Operations (Admin Adding Key)

```javascript
// 1. Admin enters LLM API key in UI
const llmApiKey = "sk-..."; // or "AIza...", "nvapi-...", etc.

// 2. Generate DEK
const dek = crypto.getRandomValues(new Uint8Array(32));

// 3. Encrypt LLM key with DEK (AES-GCM)
const encryptedKey = await aesGcmEncrypt(dek, llmApiKey);

// 4. Get list of authorized members (from backend)
const authorizedMembers = await api.get('/orgs/{id}/authorized-members');
// Returns: [{ internal_id, public_key }, ...]

// 5. Wrap DEK for EACH authorized member
const memberWrappers = [];
for (const member of authorizedMembers) {
    // Option A: Member's public key (if using asymmetric)
    // const wrapped = await rsaOaepWrap(member.public_key, dek);
    
    // Option B: Member's KEK derived from passphrase (symmetric)
    // Member provides passphrase → derives KEK → wraps DEK
    // This requires member to be online or pre-registered
    
    // Option C: Admin's KEK wraps for org recovery + each member gets wrapper
    // when they first access (lazy wrapping)
}

// 6. Send to backend
await api.post('/llm-keys', {
  provider: 'google',
  model: 'gemini-1.5-pro',
  encrypted_key: base64(encryptedKey.ciphertext + encryptedKey.iv + encryptedKey.authTag),
  org_wrapped_dek: base64(orgWrappedDek),           // for admin recovery
  member_wrapped_deks: memberWrappers.map(w => ({
    member_id: w.memberId,
    wrapped_dek: base64(w.wrappedDek)
  })),
  key_id: uuid(),
  name: 'Org Gemini Key'
});
```

### Simplified: Lazy Member Wrapping

To avoid requiring all members online during key creation:

```javascript
// Admin creates key with ONLY org wrapper
await api.post('/llm-keys', {
  provider: 'google',
  model: 'gemini-1.5-pro',
  encrypted_key: base64(encryptedKey),
  org_wrapped_dek: base64(orgWrappedDek),  // wrapped with org KEK
  // No member wrappers yet
});

// When member first submits agent task:
// 1. Backend checks member has org.agents.execute
// 2. Backend returns org_wrapped_dek + encrypted_key
// 3. Member's client derives their KEK from passphrase
// 4. Member unwraps org_wrapped_dek → gets DEK
// 5. Member re-wraps DEK with their KEK → sends back member_wrapped_dek
// 6. Backend stores member_wrapped_dek for future use
```

---

## Backend Storage

```sql
-- Organization LLM Provider Keys
CREATE TABLE llm_provider_keys (
    key_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(internal_id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    provider TEXT NOT NULL,              -- 'google', 'nvidia_nim', 'openai', 'anthropic', 'custom'
    model TEXT,                          -- default model hint
    encrypted_key BYTEA NOT NULL,        -- AES-GCM(ciphertext || iv || tag)
    org_wrapped_dek BYTEA NOT NULL,      -- AES-KW wrapped DEK (org KEK)
    key_hash TEXT NOT NULL,              -- HMAC-SHA256(llm_key) for deduplication
    active BOOLEAN NOT NULL DEFAULT true,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    CONSTRAINT unique_org_provider_name UNIQUE (organization_id, provider, name)
);

CREATE INDEX idx_llm_keys_org_active ON llm_provider_keys(organization_id, active) WHERE active;

-- Per-Member Key Wrappers (created lazily)
CREATE TABLE llm_key_member_wrappers (
    key_id UUID NOT NULL REFERENCES llm_provider_keys(key_id) ON DELETE CASCADE,
    member_id UUID NOT NULL REFERENCES users(internal_id) ON DELETE CASCADE,
    wrapped_dek BYTEA NOT NULL,          -- AES-KW wrapped DEK (member KEK)
    kek_derivation JSONB NOT NULL,       -- {algorithm, iterations, salt, hash}
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    
    PRIMARY KEY (key_id, member_id)
);
```

> **Critical**: Backend never receives KEK, DEK, or plaintext LLM key. Only stores ciphertext.

---

## Agent Task Flow

### 1. Member Submits Task

```go
// Request (from member's client)
type AgentTaskRequest struct {
    OrganizationID string `json:"organization_id"`
    Task           string `json:"task"`              // "summarize deals"
    LLMKeyID       string `json:"llm_key_id"`        // which org key to use
    Passphrase     string `json:"passphrase"`        // member's KEK passphrase
    Context        JSONB  `json:"context"`           // RAG context
}

// API Handler
func (s *AgentService) SubmitTask(ctx context.Context, req AgentTaskRequest) (string, error) {
    // 1. Verify member has org.agents.execute
    if err := s.authorize(ctx, req.OrganizationID, "org.agents.execute"); err != nil {
        return "", err
    }
    
    // 2. Get LLM key record
    key, err := s.store.GetLLMKey(ctx, req.LLMKeyID, req.OrganizationID)
    if err != nil || !key.Active {
        return "", errors.New("key not found or inactive")
    }
    
    // 3. Get or create member wrapper
    wrapper, err := s.store.GetOrCreateMemberWrapper(ctx, key.KeyID, memberID, req.Passphrase)
    if err != nil {
        return "", err  // invalid passphrase
    }
    
    // 4. Enqueue task with member's wrapped DEK (not passphrase!)
    taskID := uuid.NewV7()
    await taskQueue.Enqueue(AgentTask{
        ID:              taskID,
        OrganizationID:  req.OrganizationID,
        Task:            req.Task,
        LLMKeyID:        req.LLMKeyID,
        MemberWrappedDEK: wrapper.WrappedDEK,  // worker uses this
        MemberKEKDerivation: wrapper.KEKDerivation,
        Context:         req.Context,
    })
    
    return taskID, nil
}
```

### 2. Agent Worker Decrypts & Executes

```go
// Agent Worker (separate process)
func (w *Worker) ProcessTask(ctx context.Context, task AgentTask) error {
    // 1. Fetch encrypted key record
    key, err := w.db.GetLLMKey(ctx, task.LLMKeyID)
    if err != nil {
        return err
    }
    
    // 2. Unwrap DEK using member's wrapped DEK + derivation params
    // The worker derives KEK from the stored derivation params
    // (passphrase never sent to worker - member unwrapped client-side)
    // Actually: member already unwrapped and re-wrapped with their KEK
    // So worker just needs to unwrap using the member's KEK derivation
    
    // Wait - simpler: member's client does the decryption, sends DEK to worker?
    // NO - passphrase/DEK should not leave client
    
    // Better: Worker receives member_wrapped_dek + kek_derivation
    // Worker CANNOT derive KEK without passphrase
    // So: passphrase must be provided to worker securely
    
    // Revised: Member encrypts passphrase with worker's public key
    // Worker decrypts passphrase → derives KEK → unwraps DEK → decrypts LLM key
}

// SECURE APPROACH: Member's client does the heavy lifting
// 1. Member client: derives KEK from passphrase
// 2. Member client: unwraps member_wrapped_dek → gets DEK
// 3. Member client: decrypts encrypted_key with DEK → gets LLM key
// 4. Member client: encrypts LLM key with WORKER_PUBLIC_KEY
// 5. Member client: sends encrypted LLM key to API
// 6. API: forwards to worker
// 7. Worker: decrypts with WORKER_PRIVATE_KEY → uses LLM key → zeros memory
```

### Revised Secure Flow (Client-Side Decryption)

```javascript
// Member's Browser - Task Submission
async function submitAgentTask(task, llmKeyId, passphrase) {
    // 1. Get key record + member wrapper
    const keyRecord = await api.get(`/llm-keys/${llmKeyId}`);
    const wrapper = keyRecord.member_wrappers.find(w => w.member_id === myUserId);
    
    // 2. Derive KEK from passphrase
    const kek = await deriveKEK(passphrase, wrapper.kek_derivation);
    
    // 3. Unwrap DEK
    const dek = await aesKWUnwrap(kek, base64Decode(wrapper.wrapped_dek));
    
    // 4. Decrypt LLM key
    const llmKey = await aesGCMDecrypt(dek, base64Decode(keyRecord.encrypted_key));
    
    // 5. Encrypt LLM key for worker (worker's public key pre-distributed)
    const workerPublicKey = await getWorkerPublicKey();
    const encryptedForWorker = await hybridEncrypt(workerPublicKey, llmKey);
    
    // 6. Submit task (passphrase never leaves browser, DEK never leaves browser)
    const result = await api.post('/agent-tasks', {
        organization_id: currentOrgId,
        task: task,
        llm_key_id: llmKeyId,
        encrypted_llm_key: base64(encryptedForWorker),  // only worker can decrypt
        context: getRAGContext()
    });
    
    // 7. Zero sensitive memory
    zeroBytes(dek);
    zeroBytes(llmKey);
    zeroBytes(kek);
}
```

```go
// Agent Worker - Task Execution
func (w *Worker) ProcessTask(ctx context.Context, task AgentTask) error {
    // 1. Decrypt LLM key with worker's private key
    llmKey, err := w.decryptForWorker(task.EncryptedLLMKey)
    if err != nil {
        return err
    }
    defer zeroBytes(llmKey)
    
    // 2. Call LLM provider
    client := w.getProviderClient(task.LLMKey.Provider)
    result, err := client.Chat(ctx, ChatRequest{
        Model:    task.LLMKey.Model,
        Messages: buildMessages(task.Task, task.Context),
    })
    
    // 3. Store result
    return w.storeTaskResult(ctx, task.ID, result)
}
```

---

## Permission Model

```sql
INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'org.llm_keys.manage', 'Manage organization LLM provider keys (admins only)'),
    (gen_random_uuid(), 'org.llm_keys.read', 'View organization LLM key metadata'),
    (gen_random_uuid(), 'org.agents.execute', 'Submit agent tasks using organization LLM keys');
```

### Default Role Assignment

| Role | Permissions |
|------|-------------|
| `@everyone` | (none) |
| `Member` | `org.agents.execute` (if enabled by admin) |
| `Admin` | `org.llm_keys.manage`, `org.llm_keys.read`, `org.agents.execute` |
| `Owner` | All (via `*`) |

---

## Protobuf API

### Messages

```protobuf
message LLMProviderKey {
  string key_id = 1;
  string organization_id = 2;
  string name = 3;
  string provider = 4;
  string model = 5;
  bool active = 6;
  google.protobuf.Timestamp last_used_at = 7;
  google.protobuf.Timestamp created_at = 8;
  google.protobuf.Timestamp updated_at = 9;
}

message CreateLLMKeyRequest {
  string organization_id = 1;
  string name = 2;
  string provider = 3;
  string model = 4;
  string encrypted_key = 5;           // base64(AES-GCM)
  string org_wrapped_dek = 6;         // base64(AES-KW)
  // No member wrappers initially (lazy)
}

message CreateLLMKeyResponse {
  LLMProviderKey key = 1;
}

message ListLLMKeysRequest {
  string organization_id = 1;
}

message ListLLMKeysResponse {
  repeated LLMProviderKey keys = 1;
}

message DeleteLLMKeyRequest {
  string organization_id = 1;
  string key_id = 2;
}

// Member wrapper management (lazy)
message GetMemberWrapperRequest {
  string key_id = 1;
  string member_id = 2;  // optional, defaults to caller
}

message GetMemberWrapperResponse {
  string member_id = 1;
  string wrapped_dek = 2;          // base64(AES-KW)
  KeyDerivationParams kek_derivation = 3;
  bool exists = 4;
}

message RegisterMemberWrapperRequest {
  string key_id = 1;
  string member_id = 2;
  string wrapped_dek = 1;          // base64(AES-KW) - member re-wrapped with their KEK
  KeyDerivationParams kek_derivation = 2;
}

// Agent Tasks
message SubmitAgentTaskRequest {
  string organization_id = 1;
  string task = 2;
  string llm_key_id = 3;
  string encrypted_llm_key = 4;    // base64(hybrid encrypted for worker)
  string context = 5;              // JSON
}

message SubmitAgentTaskResponse {
  string task_id = 1;
  string status = 2;  // 'queued'
}

message AgentTaskResult {
  string task_id = 1;
  string status = 2;      // 'completed', 'failed'
  string result = 3;      // JSON
  string error = 4;
  google.protobuf.Timestamp completed_at = 5;
}

message GetAgentTaskRequest {
  string task_id = 1;
}

message ListAgentTasksRequest {
  string organization_id = 1;
  string status_filter = 2;
  int32 limit = 3;
  int32 offset = 4;
}

message ListAgentTasksResponse {
  repeated AgentTaskSummary tasks = 1;
}

message AgentTaskSummary {
  string task_id = 1;
  string task = 2;
  string status = 3;
  string llm_key_id = 4;
  google.protobuf.Timestamp created_at = 5;
  google.protobuf.Timestamp completed_at = 6;
}
```

### Service Methods

```protobuf
// LLM Key Management (org-level)
rpc CreateLLMKey (CreateLLMKeyRequest) returns (CreateLLMKeyResponse);
rpc ListLLMKeys (ListLLMKeysRequest) returns (ListLLMKeysResponse);
rpc DeleteLLMKey (DeleteLLMKeyRequest) returns (google.protobuf.Empty);

// Member Wrapper (lazy)
rpc GetMemberWrapper (GetMemberWrapperRequest) returns (GetMemberWrapperResponse);
rpc RegisterMemberWrapper (RegisterMemberWrapperRequest) returns (google.protobuf.Empty);

// Agent Execution
rpc SubmitAgentTask (SubmitAgentTaskRequest) returns (SubmitAgentTaskResponse);
rpc GetAgentTask (GetAgentTaskRequest) returns (AgentTaskResult);
rpc ListAgentTasks (ListAgentTasksRequest) returns (ListAgentTasksResponse);
```

---

## Provider Integration

| Provider | Key Format | API Endpoint | Notes |
|----------|------------|--------------|-------|
| Google Gemini | `AIza...` | `generativelanguage.googleapis.com` | Vertex AI also supported |
| NVIDIA NIM | `nvapi-...` | `integrate.api.nvidia.com` | Nemotron, Llama models |
| OpenAI | `sk-...` | `api.openai.com` | GPT-4o, GPT-4o-mini |
| Anthropic | `sk-ant-...` | `api.anthropic.com` | Claude 3.5 Sonnet/Haiku |
| Custom | Any | User-defined | OpenAI-compatible API |

---

## Security Checklist

| Risk | Mitigation |
|------|------------|
| LLM key at rest | AES-GCM encrypted, DEK wrapped per-member |
| LLM key in transit (to worker) | Hybrid encryption (worker public key) |
| Passphrase exposure | Never leaves browser; zeroed after use |
| DEK exposure | Only in browser memory; zeroed after use |
| Worker compromise | Worker private key rotated; short-lived tasks |
| Unauthorized task submission | `org.agents.execute` + valid member wrapper |
| Key reuse across orgs | `organization_id` FK isolation |
| Admin key recovery | `org_wrapped_dek` with org KEK (offline) |

---

## Audit Logging

```go
type LLMAuditEntry struct {
    AuditID        UUID
    OrganizationID UUID
    ActorID        UUID    // member internal_id
    Action         string  // "create_llm_key", "delete_llm_key", "submit_agent_task", "register_wrapper"
    ResourceType   string  // "llm_key", "agent_task", "member_wrapper"
    ResourceID     UUID
    Details        JSONB   // { "provider": "google", "model": "gemini-1.5-pro", "key_id": "..." }
    CreatedAt      TIMESTAMPTZ
}
```

---

## Implementation Order

1. **Migrations**: `llm_provider_keys`, `llm_key_member_wrappers`, permissions
2. **Store**: `LLMKeyStore` interface + Postgres impl
3. **Domain**: `internal/domain/llm/llm_keys.go` — standalone functions
4. **Proto**: Messages + 8 RPCs
5. **Generate**: `make generate`
6. **Service**: Key mgmt (3) + wrapper (2) + agent tasks (3)
7. **Client SDK**: TypeScript encryption (derive KEK, wrap/unwrap, hybrid encrypt)
8. **Agent Worker**: Separate Go service (decrypts hybrid, calls LLM)
9. **Queue**: Redis Streams for task queue
10. **Tests**: Unit + integration + E2E encryption tests

---

## Open Decisions

1. **Worker public key distribution**: Embed in UI build? Fetch from API?
2. **Queue encryption**: Encrypt task payload with worker public key?
3. **Provider extensibility**: Plugin interface for custom providers?
4. **Rate limiting**: Per-key? Per-org? Per-provider?
5. **Cost tracking**: Token usage per key/org?
6. **Key health checks**: Validate key works without exposing it?
7. **Org KEK management**: How do admins derive org KEK? (shared passphrase? HSM?)
8. **Wrapper rotation**: When member changes passphrase, re-wrap DEK?