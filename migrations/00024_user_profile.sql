-- +goose Up
ALTER TABLE sys_user
    ADD COLUMN IF NOT EXISTS bio varchar(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS profile_links jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
-- Preserve user-authored profiles during rollback.
SELECT 1;
