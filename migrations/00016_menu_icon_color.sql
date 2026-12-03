-- +goose Up
ALTER TABLE sys_menu ADD COLUMN IF NOT EXISTS icon_color text
    CONSTRAINT sys_menu_icon_color_check CHECK (
        icon_color IS NULL OR (icon IS NOT NULL AND icon_color ~ '^#[0-9A-Fa-f]{6}$')
    );

-- +goose Down
-- Preserve configured icon colors during an application rollback.
SELECT 1;
