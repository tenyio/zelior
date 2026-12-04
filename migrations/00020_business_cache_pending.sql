-- +goose Up
CREATE TABLE sys_business_cache_pending (
    kind text NOT NULL CHECK (kind IN ('parameter', 'dict')),
    key text NOT NULL,
    retry_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, key)
);

CREATE INDEX sys_business_cache_pending_retry_idx ON sys_business_cache_pending (retry_at, kind, key);

INSERT INTO sys_business_cache_pending (kind, key)
SELECT 'parameter', key FROM sys_parameter
UNION ALL
SELECT 'dict', code FROM sys_dict_type;

-- +goose Down
DROP TABLE sys_business_cache_pending;
