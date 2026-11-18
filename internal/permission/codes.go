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
)

// Everyone is the set of permissions seeded on the @everyone role at
// organization creation.
var Everyone = []string{
	OrgRead,
	MembersRead,
	RolesRead,
}
