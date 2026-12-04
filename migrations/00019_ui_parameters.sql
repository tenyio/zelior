-- +goose Up
INSERT INTO sys_parameter (key, value_type, value, description, required)
VALUES
    ('ui.app_name', 'STRING', 'Zelior', '登录后的后台名称，长度为 1 至 40 个字符。', true),
    ('ui.default_page_size', 'INTEGER', '10', '管理列表的初始每页条数，可选 10、20、30、40 或 50。', true)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
-- Keep administrator settings when rolling back the application.
SELECT 1;
