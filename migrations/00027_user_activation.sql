-- +goose Up
ALTER TABLE sys_user
    ADD COLUMN IF NOT EXISTS activation_code_hash text,
    ADD COLUMN IF NOT EXISTS activation_expires_at timestamptz;

-- Revoke sessions for known shared credentials from pre-release deployments.
UPDATE sys_user u
SET activation_code_hash = '', password_hash = 'activation:' || u.password_hash,
    session_version = session_version + 1,
    version = version + 1, updated_at = now()
WHERE u.password_hash LIKE '$argon2id$%'
AND (
    u.password_hash = (SELECT value FROM sys_parameter WHERE key = 'sys.init.password')
    OR EXISTS (SELECT 1 FROM sys_user peer WHERE peer.id <> u.id AND peer.password_hash = u.password_hash)
)
AND NOT EXISTS (
    SELECT 1 FROM sys_user_role ur JOIN sys_role r ON r.id = ur.role_id
    WHERE ur.user_id = u.id AND r.code = 'SUPER_ADMIN'
);

-- +goose Down
-- Preserve activation requirements so a rollback cannot re-enable shared passwords.
SELECT 1;
