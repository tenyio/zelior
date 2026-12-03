-- +goose Up
INSERT INTO sys_menu (kind, title, route_path, permission_code, sort_order)
VALUES ('PAGE', '服务监控', '#monitor', 'system:monitor:read', 60)
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Keep the monitor menu and its role grants during application rollback.
SELECT 1;
