-- Record Service permissions
-- Registered so roles in membership can reference them.

INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'record.create', 'Create CRM records'),
    (gen_random_uuid(), 'record.read',   'View CRM records'),
    (gen_random_uuid(), 'record.update', 'Edit CRM records'),
    (gen_random_uuid(), 'record.delete', 'Delete CRM records');
