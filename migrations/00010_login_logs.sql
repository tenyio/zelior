-- +goose Up
CREATE TABLE IF NOT EXISTS sys_login_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id text NOT NULL,
    username text NOT NULL,
    user_id bigint,
    ip_address inet,
    result text NOT NULL CHECK (result IN ('SUCCESS', 'FAILURE', 'RATE_LIMITED')),
    reason text,
    duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sys_login_log_created_idx ON sys_login_log (created_at, id);
CREATE INDEX IF NOT EXISTS sys_login_log_request_idx ON sys_login_log (request_id);

INSERT INTO sys_menu (kind, title, route_path, permission_code, sort_order)
VALUES ('PAGE', '登录日志', '#login-logs', 'system:login-log:list', 50)
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT id, 'BUTTON', '查看登录日志详情', 'system:login-log:read', 10
FROM sys_menu WHERE permission_code = 'system:login-log:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Preserve historical login logs and grants if application code is rolled back.
SELECT 1;
