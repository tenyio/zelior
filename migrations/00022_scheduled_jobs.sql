-- +goose Up
SELECT pg_advisory_xact_lock('x5A454C49'::bit(32)::integer, 1);

CREATE TABLE IF NOT EXISTS sys_job (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code varchar(64) NOT NULL UNIQUE,
    name varchar(100) NOT NULL,
    cron varchar(100) NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    next_run_at timestamptz,
    last_run_at timestamptz,
    last_status varchar(16) CHECK (last_status IN ('SUCCEEDED', 'FAILED', 'SKIPPED')),
    last_deleted bigint NOT NULL DEFAULT 0,
    version bigint NOT NULL DEFAULT 1,
    CHECK (enabled = (next_run_at IS NOT NULL))
);

INSERT INTO sys_job (code, name, cron, next_run_at)
VALUES
    ('audit.login.cleanup', '清理登录日志', '*/15 * * * *',
        date_bin(interval '15 minutes', now(), '2000-01-01 00:00:00+00'::timestamptz) + interval '15 minutes'),
    ('audit.operation.cleanup', '清理操作日志', '*/15 * * * *',
        date_bin(interval '15 minutes', now(), '2000-01-01 00:00:00+00'::timestamptz) + interval '15 minutes')
ON CONFLICT (code) DO NOTHING;

INSERT INTO sys_menu (kind, title, sort_order)
SELECT 'CATALOG', '运维审计', 30
WHERE NOT EXISTS (SELECT 1 FROM sys_menu WHERE parent_id IS NULL AND kind = 'CATALOG' AND title = '运维审计');

INSERT INTO sys_menu (parent_id, kind, title, route_path, permission_code, sort_order)
SELECT id, 'PAGE', '任务管理', '/jobs', 'system:job:list', 70
FROM sys_menu WHERE parent_id IS NULL AND kind = 'CATALOG' AND title = '运维审计'
ORDER BY (status = 'ENABLED') DESC, sort_order, id LIMIT 1
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT id, 'BUTTON', '编辑任务', 'system:job:update', 10
FROM sys_menu WHERE permission_code = 'system:job:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Preserve the menu, grants, schedules, and execution results during rollback.
SELECT 1;
