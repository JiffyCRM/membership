package audit

// Event types appended by membership after successful in-org mutations.
// These must match the log service catalogue.
const (
	EventCreateOrganization = "create-organization"
	EventCreateRole         = "create-role"
	EventUpdateRole         = "update-role"
	EventDeleteRole         = "delete-role"
	EventReorderRoles       = "reorder-roles"
	EventAssignRoles        = "assign-roles"
	EventRemoveRoles        = "remove-roles"
	EventRemoveMember       = "remove-member"
)
