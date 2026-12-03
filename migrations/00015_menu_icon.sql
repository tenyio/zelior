-- +goose Up
ALTER TABLE sys_menu ADD COLUMN IF NOT EXISTS icon text
    CONSTRAINT sys_menu_icon_check CHECK (
        icon IS NULL OR (kind IN ('CATALOG', 'PAGE') AND icon ~ '^[a-z][a-z0-9-]{0,63}$')
    );

-- +goose Down
-- Preserve configured icons during an application rollback.
SELECT 1;
