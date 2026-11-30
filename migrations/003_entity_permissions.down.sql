-- Revert: remove entity service permission seeds

DELETE FROM permission
WHERE code IN (
    'entity.definition.create',
    'entity.definition.read',
    'entity.definition.update',
    'entity.definition.delete',
    'entity.field.create',
    'entity.field.read',
    'entity.field.update',
    'entity.field.delete'
);
