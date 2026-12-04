-- +goose Up
CREATE TABLE IF NOT EXISTS sys_parameter (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key text NOT NULL UNIQUE CHECK (char_length(key) <= 100 AND key ~ '^[a-z][a-z0-9_-]*(\.[a-z0-9_-]+)*$'),
    value_type text NOT NULL CHECK (value_type IN ('STRING', 'INTEGER', 'BOOLEAN', 'JSON')),
    value text NOT NULL CHECK (char_length(value) <= 4096),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 300),
    required boolean NOT NULL DEFAULT false,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO sys_menu (parent_id, kind, title, route_path, permission_code, sort_order, icon)
VALUES ((SELECT parent_id FROM sys_menu WHERE permission_code = 'system:menu:list'),
    'PAGE', '参数管理', '/parameters', 'system:parameter:list', 70, 'sliders-horizontal')
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT m.id, 'BUTTON', p.title, p.code, p.sort
FROM sys_menu m CROSS JOIN (VALUES
    ('查看参数', 'system:parameter:read', 10),
    ('新增参数', 'system:parameter:create', 20),
    ('编辑参数', 'system:parameter:update', 30),
    ('删除参数', 'system:parameter:delete', 40)
) p(title, code, sort)
WHERE m.permission_code = 'system:parameter:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Preserve stored parameters and their menu grants during application rollback.
SELECT 1;
