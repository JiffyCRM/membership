-- Email Service permissions
-- Registered so roles in membership can reference them.

INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'email.mailbox.read', 'View connected mailboxes'),
    (gen_random_uuid(), 'email.mailbox.manage', 'Connect, disconnect, and manage mailbox settings'),
    (gen_random_uuid(), 'email.message.read', 'Read ordinary email messages'),
    (gen_random_uuid(), 'email.message.send', 'Send emails from CRM'),
    (gen_random_uuid(), 'email.tag.manage', 'Create, update, and delete email tags'),
    (gen_random_uuid(), 'email.association.manage', 'Create and remove email-to-CRM-record associations'),
    (gen_random_uuid(), 'email.sensitivity.manage', 'Manage message sensitivity and sensitive email addresses'),
    (gen_random_uuid(), 'email.sensitive.read', 'Read sensitive emails, subject to all other access restrictions');
