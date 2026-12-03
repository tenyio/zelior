-- +goose Up
INSERT INTO sys_menu (kind, title, route_path, permission_code, sort_order)
VALUES ('PAGE', '操作日志', '#operation-logs', 'system:operation-log:list', 40)
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT id, 'BUTTON', '查看日志详情', 'system:operation-log:read', 10
FROM sys_menu WHERE permission_code = 'system:operation-log:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Keep shared menu records and role grants during application rollback.
SELECT 1;
