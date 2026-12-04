-- +goose Up
SELECT pg_advisory_xact_lock('x5A454C49'::bit(32)::integer, 1);

-- +goose StatementBegin
DO $$
DECLARE
    admin_role_id bigint;
BEGIN
    SELECT id INTO STRICT admin_role_id FROM sys_role WHERE code = 'SUPER_ADMIN';
    IF (SELECT count(*) FROM sys_user_role WHERE role_id = admin_role_id) > 1 THEN
        RAISE EXCEPTION 'Multiple SUPER_ADMIN members exist. Identify and retain the original setup administrator before migrating.';
    END IF;
    EXECUTE format('CREATE UNIQUE INDEX sys_user_role_single_super_admin_idx ON sys_user_role (role_id) WHERE role_id = %s', admin_role_id);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP INDEX sys_user_role_single_super_admin_idx;
