-- +goose Up
WITH system_pages(permission_code, route_path) AS (
    VALUES
        ('system:user:list', '#users'),
        ('system:role:list', '#roles'),
        ('system:menu:list', '#menus'),
        ('system:operation-log:list', '#operation-logs'),
        ('system:login-log:list', '#login-logs'),
        ('system:monitor:read', '#monitor')
),
root_pages AS (
    SELECT m.id, p.route_path
    FROM sys_menu m JOIN system_pages p ON p.permission_code = m.permission_code
    WHERE m.parent_id IS NULL AND m.kind IN ('PAGE', 'BUTTON')
),
existing_catalog AS (
    SELECT id FROM sys_menu
    WHERE parent_id IS NULL AND kind = 'CATALOG' AND title = '系统管理' AND status = 'ENABLED'
    ORDER BY sort_order, id LIMIT 1
),
new_catalog AS (
    INSERT INTO sys_menu (kind, title, sort_order)
    SELECT 'CATALOG', '系统管理', 10
    WHERE EXISTS (SELECT 1 FROM root_pages) AND NOT EXISTS (SELECT 1 FROM existing_catalog)
    RETURNING id
),
catalog AS (
    SELECT id FROM existing_catalog UNION ALL SELECT id FROM new_catalog
)
UPDATE sys_menu m
SET parent_id = catalog.id, kind = 'PAGE',
    route_path = CASE WHEN m.kind = 'BUTTON' THEN root_pages.route_path ELSE m.route_path END,
    version = m.version + 1, updated_at = now()
FROM root_pages CROSS JOIN catalog
WHERE m.id = root_pages.id;

-- +goose Down
-- Retain the catalog hierarchy, subsequent edits, and existing role grants.
SELECT 1;
