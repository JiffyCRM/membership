-- Revert: remove email service permission seeds

DELETE FROM permission
WHERE code IN (
    'email.mailbox.read',
    'email.mailbox.manage',
    'email.message.read',
    'email.message.send',
    'email.tag.manage',
    'email.association.manage',
    'email.sensitivity.manage',
    'email.sensitive.read'
);
