-- +goose Up
INSERT INTO sys_parameter (key, value_type, value, description, required)
VALUES ('sys.init.password', 'STRING', '', '新增用户和普通用户重置时使用的初始密码。', true)
ON CONFLICT (key) DO UPDATE SET required = true;

INSERT INTO sys_business_cache_pending (kind, key)
VALUES ('parameter', 'sys.init.password')
ON CONFLICT (kind, key) DO UPDATE SET retry_at = now();

INSERT INTO sys_dict_type (code, name) VALUES ('sys_yes_no', '是否')
ON CONFLICT (code) DO NOTHING;

INSERT INTO sys_dict_item (type_id, value, label, sort_order)
SELECT d.id, item.value, item.label, item.sort_order
FROM sys_dict_type d
CROSS JOIN (VALUES ('true', '是', 10), ('false', '否', 20)) AS item(value, label, sort_order)
WHERE d.code = 'sys_yes_no'
ON CONFLICT (type_id, value) DO NOTHING;

INSERT INTO sys_business_cache_pending (kind, key) VALUES ('dict', 'sys_yes_no')
ON CONFLICT (kind, key) DO UPDATE SET retry_at = now();

-- +goose Down
-- Preserve administrator configuration during rollback.
SELECT 1;
