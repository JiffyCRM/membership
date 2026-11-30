-- Entity Service permissions
-- Registered so roles in membership can reference them.

INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'entity.definition.create', 'Create entity definitions'),
    (gen_random_uuid(), 'entity.definition.read',   'View entity definitions'),
    (gen_random_uuid(), 'entity.definition.update', 'Edit entity definitions'),
    (gen_random_uuid(), 'entity.definition.delete', 'Delete entity definitions'),
    (gen_random_uuid(), 'entity.field.create',      'Create field definitions'),
    (gen_random_uuid(), 'entity.field.read',        'View field definitions'),
    (gen_random_uuid(), 'entity.field.update',      'Edit field definitions'),
    (gen_random_uuid(), 'entity.field.delete',      'Delete field definitions');
