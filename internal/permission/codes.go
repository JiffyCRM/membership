package permission

const (
	// Wildcard grants every permission. It is reserved for the bootstrap Owner
	// role and is never assignable through role or invitation APIs.
	Wildcard = "*"

	OrgRead           = "org.organization.read"
	OrgUpdate         = "org.organization.update"
	MembersRead       = "org.members.read"
	MembersManage     = "org.members.manage"
	RolesRead         = "org.roles.read"
	RolesManage       = "org.roles.manage"
	RolesAssign       = "org.roles.assign"
	InvitationsRead   = "org.invitations.read"
	InvitationsManage = "org.invitations.manage"

	// Entity service permissions (owned by the entity service, registered here
	// so roles can reference them).
	EntityDefinitionCreate = "entity.definition.create"
	EntityDefinitionRead   = "entity.definition.read"
	EntityDefinitionUpdate = "entity.definition.update"
	EntityDefinitionDelete = "entity.definition.delete"

	EntityFieldCreate = "entity.field.create"
	EntityFieldRead   = "entity.field.read"
	EntityFieldUpdate = "entity.field.update"
	EntityFieldDelete = "entity.field.delete"

	// Email service permissions (owned by the email service, registered here
	// so roles can reference them).
	EmailMailboxRead       = "email.mailbox.read"
	EmailMailboxManage     = "email.mailbox.manage"
	EmailMessageRead       = "email.message.read"
	EmailMessageSend       = "email.message.send"
	EmailTagManage         = "email.tag.manage"
	EmailAssociationManage = "email.association.manage"
	EmailSensitivityManage = "email.sensitivity.manage"
	EmailSensitiveRead     = "email.sensitive.read"

	// Log service permissions (owned by the log service, registered here
	// so roles can reference them).
	LogRead = "log.read"

	// BYOK LLM provider key permissions (seeded in migration 002).
	LLMKeysRead   = "org.llm_keys.read"
	LLMKeysManage = "org.llm_keys.manage"
	AgentsExecute = "org.agents.execute"
)

// Everyone is the set of permissions seeded on the @everyone role at
// organization creation.
var Everyone = []string{
	OrgRead,
	MembersRead,
	RolesRead,
}
