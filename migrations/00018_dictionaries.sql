-- +goose Up
CREATE TABLE IF NOT EXISTS sys_dict_type (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL UNIQUE CHECK (char_length(code) <= 100 AND code ~ '^[a-z][a-z0-9_-]*(\.[a-z0-9_-]+)*$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sys_dict_item (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    type_id bigint NOT NULL REFERENCES sys_dict_type(id),
    value text NOT NULL CHECK (char_length(value) BETWEEN 1 AND 100),
    label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 100),
    sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order BETWEEN 0 AND 999999),
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (type_id, value)
);
CREATE INDEX IF NOT EXISTS sys_dict_item_type_order_idx ON sys_dict_item (type_id, sort_order, id);

INSERT INTO sys_menu (parent_id, kind, title, route_path, permission_code, sort_order, icon)
VALUES ((SELECT parent_id FROM sys_menu WHERE permission_code = 'system:menu:list'),
    'PAGE', '字典管理', '/dict-types', 'system:dict:list', 80, 'book-open')
ON CONFLICT (permission_code) DO NOTHING;

INSERT INTO sys_menu (parent_id, kind, title, permission_code, sort_order)
SELECT m.id, 'BUTTON', p.title, p.code, p.sort
FROM sys_menu m CROSS JOIN (VALUES
    ('查看字典', 'system:dict:read', 10),
    ('新增字典及明细', 'system:dict:create', 20),
    ('编辑字典及明细', 'system:dict:update', 30),
    ('删除字典及明细', 'system:dict:delete', 40)
) p(title, code, sort)
WHERE m.permission_code = 'system:dict:list'
ON CONFLICT (permission_code) DO NOTHING;

-- +goose Down
-- Preserve dictionary configuration and menu grants on application rollback.
SELECT 1;
