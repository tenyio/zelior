-- +goose Up
ALTER TABLE sys_menu
    ADD COLUMN IF NOT EXISTS open_mode text NOT NULL DEFAULT 'INTERNAL',
    ADD COLUMN IF NOT EXISTS target_url text CONSTRAINT sys_menu_open_mode_check CHECK (
        (open_mode = 'INTERNAL' AND target_url IS NULL) OR
        (kind = 'PAGE' AND open_mode IN ('IFRAME', 'NEW_WINDOW') AND route_path IS NULL AND target_url IS NOT NULL)
    );

-- +goose Down
-- Keep configured menu destinations and their grants.
SELECT 1;
