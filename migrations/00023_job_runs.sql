-- +goose Up
SELECT pg_advisory_xact_lock('x5A454C49'::bit(32)::integer, 1);

CREATE TABLE IF NOT EXISTS sys_job_run (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_id bigint NOT NULL REFERENCES sys_job(id),
    source varchar(16) NOT NULL CHECK (source IN ('SCHEDULED', 'MANUAL')),
    status varchar(16) NOT NULL CHECK (status IN ('SUCCEEDED', 'FAILED', 'SKIPPED')),
    actor_id bigint,
    actor_username text,
    request_id text,
    started_at timestamptz NOT NULL,
    finished_at timestamptz NOT NULL,
    duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
    deleted_rows bigint NOT NULL CHECK (deleted_rows >= 0),
    result_code varchar(32),
    CHECK ((source = 'MANUAL') = (actor_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS sys_job_run_job_id_idx ON sys_job_run (job_id, id DESC);

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT page.id, 'BUTTON', action.title, action.permission_code, action.sort_order
FROM sys_menu page
CROSS JOIN (VALUES
    ('执行一次', 'system:job:run', 20),
    ('执行日志', 'system:job:log:list', 30)
) AS action(title, permission_code, sort_order)
WHERE page.permission_code = 'system:job:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Preserve execution history and permissions during rollback.
SELECT 1;
