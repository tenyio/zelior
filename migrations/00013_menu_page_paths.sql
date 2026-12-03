-- +goose Up
UPDATE sys_menu
SET route_path = '/' || substring(route_path FROM 2),
    version = version + 1,
    updated_at = now()
WHERE kind = 'PAGE' AND route_path ~ '^#[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$';

-- +goose Down
-- Retain canonical paths and subsequent menu edits.
SELECT 1;
