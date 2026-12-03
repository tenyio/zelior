-- +goose Up
INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
VALUES (
    (SELECT id FROM sys_menu WHERE kind = 'PAGE' AND permission_code = 'system:user:list'),
    'BUTTON', '重置用户密码', 'system:user:reset-password', 60
);

-- +goose Down
DELETE FROM sys_role_menu
WHERE menu_id IN (SELECT id FROM sys_menu WHERE permission_code = 'system:user:reset-password');
DELETE FROM sys_menu WHERE permission_code = 'system:user:reset-password';
