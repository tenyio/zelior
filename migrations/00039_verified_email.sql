-- +goose Up
ALTER TABLE sys_user ADD COLUMN email_verified boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX sys_user_verified_email_idx ON sys_user (lower(email)) WHERE email_verified;
ALTER TABLE sys_user ADD CONSTRAINT verified_email_present CHECK (NOT email_verified OR email <> '');
INSERT INTO sys_role (code, name) VALUES ('REGISTERED_USER', '普通注册用户');
INSERT INTO sys_parameter (key, value_type, value, description, required) VALUES
('sys.user.register.enabled', 'BOOLEAN', 'false', '允许邮箱注册。需要配置邮件服务并启用邮箱后缀。', true),
('sys.user.register.role', 'STRING', 'REGISTERED_USER', '注册默认角色编码。只允许启用且未分配菜单的普通角色。', true),
('sys.email.code.ttl', 'INTEGER', '300', '邮箱验证码有效秒数（60 至 900）。', true),
('sys.email.code.interval', 'INTEGER', '60', '邮箱验证码重发间隔秒数（30 至 300）。', true);

-- +goose Down
DELETE FROM sys_parameter WHERE key IN ('sys.user.register.enabled','sys.user.register.role','sys.email.code.ttl','sys.email.code.interval');
DELETE FROM sys_role WHERE code = 'REGISTERED_USER' AND NOT EXISTS (SELECT 1 FROM sys_user_role WHERE role_id=sys_role.id) AND NOT EXISTS (SELECT 1 FROM sys_role_menu WHERE role_id=sys_role.id);
ALTER TABLE sys_user DROP COLUMN email_verified;
