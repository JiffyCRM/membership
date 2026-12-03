-- Revert: remove record service permission seeds

DELETE FROM permission
WHERE code IN (
    'record.create',
    'record.read',
    'record.update',
    'record.delete'
);
