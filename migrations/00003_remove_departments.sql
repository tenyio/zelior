-- +goose Up
ALTER TABLE sys_user DROP COLUMN org_id;
ALTER TABLE sys_operation_log DROP COLUMN org_id;
ALTER TABLE sys_role DROP COLUMN scope_type, DROP COLUMN include_descendants;
DROP TABLE sys_role_org;
DROP TABLE sys_org;

DELETE FROM sys_role_menu
WHERE menu_id IN (
    SELECT id FROM sys_menu
    WHERE permission_code LIKE 'system:org:%' OR route_path IN ('/orgs', '/departments', '#departments')
);
UPDATE sys_menu
SET status = 'DISABLED', permission_code = NULL, version = version + 1, updated_at = now()
WHERE permission_code LIKE 'system:org:%' OR route_path IN ('/orgs', '/departments', '#departments');
UPDATE auth_policy_revision SET revision = revision + 1 WHERE id = 1;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    RAISE EXCEPTION 'Department data can only be restored from a pre-upgrade backup';
END
$$;
-- +goose StatementEnd
