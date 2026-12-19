-- Revert: remove log service permission seeds

DELETE FROM permission
WHERE code IN (
    'log.read'
);
