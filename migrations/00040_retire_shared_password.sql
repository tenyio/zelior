-- +goose Up
DELETE FROM sys_parameter WHERE key = 'sys.init.password';

-- Non-NULL marks a pending account across management, recovery and OIDC.
-- This sentinel cannot match a SHA-256 digest. A reset issues a fresh code.
UPDATE sys_user
SET password_hash = '', activation_code_hash = 'revoked', activation_expires_at = NULL,
    session_version = session_version + 1, version = version + 1, updated_at = now()
WHERE activation_code_hash IS NOT NULL;

-- +goose Down
-- Restore the previous schema's required row only. Never restore credentials.
INSERT INTO sys_parameter (key, value_type, value, description, required)
VALUES ('sys.init.password', 'STRING', '', '旧版账号激活配置，回退后须重新设置。', true)
ON CONFLICT (key) DO NOTHING;
