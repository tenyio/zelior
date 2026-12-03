-- +goose Up
INSERT INTO sys_menu (kind, title, permission_code)
VALUES ('BUTTON', '分配用户角色', 'system:user:grant');

-- +goose Down
DELETE FROM sys_role_menu
WHERE menu_id IN (SELECT id FROM sys_menu WHERE permission_code = 'system:user:grant');
DELETE FROM sys_menu WHERE permission_code = 'system:user:grant';
