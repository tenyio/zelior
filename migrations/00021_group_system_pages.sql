-- +goose Up
-- Use the same transaction lock as menu and role policy writes.
SELECT pg_advisory_xact_lock('x5A454C49'::bit(32)::integer, 1);

WITH page_groups(permission_code, route_path, catalog_title, catalog_order) AS (
    VALUES
        ('system:parameter:list', '/parameters', '系统配置', 20),
        ('system:dict:list', '/dict-types', '系统配置', 20),
        ('system:operation-log:list', '/operation-logs', '运维审计', 30),
        ('system:login-log:list', '/login-logs', '运维审计', 30),
        ('system:monitor:read', '/monitor', '运维审计', 30)
),
pages_to_move AS (
    SELECT page.id, groups.catalog_title, groups.catalog_order
    FROM page_groups groups
    JOIN sys_menu page ON page.permission_code = groups.permission_code
        AND page.route_path = groups.route_path AND page.kind = 'PAGE' AND page.open_mode = 'INTERNAL'
    JOIN sys_menu parent ON parent.id = page.parent_id
    WHERE parent.parent_id IS NULL AND parent.kind = 'CATALOG'
        AND parent.title = '系统管理' AND parent.status = 'ENABLED'
),
needed_catalogs AS (
    SELECT DISTINCT catalog_title, catalog_order FROM pages_to_move
),
existing_catalogs AS (
    SELECT DISTINCT ON (menu.title) menu.id, menu.title
    FROM sys_menu menu JOIN needed_catalogs needed ON needed.catalog_title = menu.title
    WHERE menu.parent_id IS NULL AND menu.kind = 'CATALOG' AND menu.status = 'ENABLED'
    ORDER BY menu.title, menu.sort_order, menu.id
),
new_catalogs AS (
    INSERT INTO sys_menu (kind, title, sort_order)
    SELECT 'CATALOG', needed.catalog_title, needed.catalog_order
    FROM needed_catalogs needed
    WHERE NOT EXISTS (
        SELECT 1 FROM sys_menu menu WHERE menu.parent_id IS NULL
            AND menu.kind = 'CATALOG' AND menu.title = needed.catalog_title
    )
    ORDER BY needed.catalog_order
    RETURNING id, title
),
catalogs AS (
    SELECT id, title FROM existing_catalogs
    UNION ALL
    SELECT id, title FROM new_catalogs
)
UPDATE sys_menu menu
SET parent_id = catalog.id, version = menu.version + 1, updated_at = now()
FROM pages_to_move page JOIN catalogs catalog ON catalog.title = page.catalog_title
WHERE menu.id = page.id;

-- +goose Down
-- Preserve the menu hierarchy and subsequent edits during application rollback.
SELECT 1;
