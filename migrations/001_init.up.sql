CREATE TABLE organization (
    organization_id UUID PRIMARY KEY,
    name            TEXT NOT NULL,
    slug            TEXT,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'suspended')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX organization_slug_unique
    ON organization (lower(slug))
    WHERE slug IS NOT NULL;

CREATE TABLE organization_member (
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    internal_id     UUID NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('invited', 'active', 'suspended')),
    joined_at       TIMESTAMPTZ,
    invited_by      UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, internal_id)
);

CREATE INDEX organization_member_internal_id_idx
    ON organization_member (internal_id);

CREATE TABLE role (
    role_id         UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    position        INTEGER NOT NULL CHECK (position BETWEEN 0 AND 1000000),
    is_everyone     BOOLEAN NOT NULL DEFAULT false,
    is_default      BOOLEAN NOT NULL DEFAULT false,
    color           TEXT,
    hoist           BOOLEAN NOT NULL DEFAULT false,
    mentionable     BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT role_organization_position_unique UNIQUE (organization_id, position)
        DEFERRABLE INITIALLY IMMEDIATE,
    UNIQUE (organization_id, role_id)
);

CREATE UNIQUE INDEX role_organization_name_unique
    ON role (organization_id, lower(name));

CREATE UNIQUE INDEX role_one_everyone_unique
    ON role (organization_id)
    WHERE is_everyone;

CREATE TABLE permission (
    permission_id UUID PRIMARY KEY,
    code          TEXT NOT NULL UNIQUE,
    description   TEXT NOT NULL DEFAULT ''
);

CREATE TABLE role_permission (
    role_id       UUID NOT NULL REFERENCES role(role_id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permission(permission_id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE INDEX role_permission_permission_id_idx
    ON role_permission (permission_id);

CREATE TABLE user_role (
    organization_id UUID NOT NULL,
    internal_id     UUID NOT NULL,
    role_id         UUID NOT NULL,
    assigned_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by     UUID,
    PRIMARY KEY (organization_id, internal_id, role_id),
    FOREIGN KEY (organization_id, internal_id)
        REFERENCES organization_member (organization_id, internal_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, role_id)
        REFERENCES role (organization_id, role_id) ON DELETE CASCADE
);

CREATE INDEX user_role_role_id_idx
    ON user_role (role_id);

CREATE TABLE organization_invitation (
    invitation_id       UUID PRIMARY KEY,
    organization_id     UUID NOT NULL REFERENCES organization(organization_id) ON DELETE CASCADE,
    email_hash          BYTEA NOT NULL,
    invited_internal_id UUID,
    invited_by          UUID NOT NULL,
    token_hash          BYTEA NOT NULL UNIQUE,
    status              TEXT NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'accepted', 'revoked', 'expired')),
    expires_at          TIMESTAMPTZ NOT NULL,
    accepted_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, invitation_id)
);

CREATE UNIQUE INDEX organization_invitation_pending_email_unique
    ON organization_invitation (organization_id, email_hash)
    WHERE status = 'pending';

CREATE INDEX organization_invitation_org_status_idx
    ON organization_invitation (organization_id, status);

CREATE TABLE organization_invitation_role (
    organization_id UUID NOT NULL,
    invitation_id   UUID NOT NULL,
    role_id         UUID NOT NULL,
    PRIMARY KEY (invitation_id, role_id),
    FOREIGN KEY (organization_id, invitation_id)
        REFERENCES organization_invitation (organization_id, invitation_id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, role_id)
        REFERENCES role (organization_id, role_id) ON DELETE CASCADE
);

CREATE INDEX organization_invitation_role_role_id_idx
    ON organization_invitation_role (role_id);

INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'org.organization.read',   'View the organization and its basic settings'),
    (gen_random_uuid(), 'org.organization.update', 'Edit the organization name, slug, and status'),
    (gen_random_uuid(), 'org.members.read',        'View organization members and their roles'),
    (gen_random_uuid(), 'org.members.manage',      'Suspend, reactivate, and remove members below your highest role'),
    (gen_random_uuid(), 'org.roles.read',          'View roles and the permission catalogue'),
    (gen_random_uuid(), 'org.roles.manage',        'Create, edit, reorder, and delete roles below your highest role'),
    (gen_random_uuid(), 'org.roles.assign',        'Assign and remove roles below your highest role'),
    (gen_random_uuid(), 'org.invitations.read',    'View organization invitations'),
    (gen_random_uuid(), 'org.invitations.manage',  'Create and revoke invitations'),
    (gen_random_uuid(), '*',                       'Grants every permission. Reserved for the Owner role.');
