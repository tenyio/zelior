-- +goose Up
INSERT INTO sys_menu (kind, title, route_path, permission_code, sort_order) VALUES
    ('PAGE', '用户管理', '#users', 'system:user:list', 10),
    ('PAGE', '角色管理', '#roles', 'system:role:list', 20)
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT parent.id, 'BUTTON', entry.title, entry.permission_code, entry.sort_order
FROM (VALUES
    ('system:user:list', '查看用户详情', 'system:user:read', 10),
    ('system:user:list', '新增用户', 'system:user:create', 20),
    ('system:user:list', '编辑用户', 'system:user:update', 30),
    ('system:user:list', '删除用户', 'system:user:delete', 40),
    ('system:role:list', '查看角色详情', 'system:role:read', 10),
    ('system:role:list', '新增角色', 'system:role:create', 20),
    ('system:role:list', '编辑角色', 'system:role:update', 30),
    ('system:role:list', '删除角色', 'system:role:delete', 40),
    ('system:role:list', '分配菜单权限', 'system:role:grant', 50)
) AS entry(parent_code, title, permission_code, sort_order)
LEFT JOIN sys_menu parent ON parent.permission_code = entry.parent_code AND parent.kind = 'PAGE'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Keep shared menu records and role grants when rolling back application code.
SELECT 1;
