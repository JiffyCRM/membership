-- Log service permissions
-- Registered so roles in membership can reference them.

INSERT INTO permission (permission_id, code, description) VALUES
    (gen_random_uuid(), 'log.read', 'View organization audit log');
