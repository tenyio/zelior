-- +goose Up
INSERT INTO sys_menu (kind, title, route_path, permission_code, sort_order)
VALUES ('PAGE', '菜单管理', '#menus', 'system:menu:list', 30)
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT id, 'BUTTON', '查看菜单详情', 'system:menu:read', 10
FROM sys_menu WHERE permission_code = 'system:menu:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Keep menu nodes and role relationships when rolling back application code.
SELECT 1;
