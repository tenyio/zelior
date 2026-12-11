-- +goose Up
DROP TABLE sys_business_cache_pending;

-- +goose Down
CREATE TABLE sys_business_cache_pending (
    kind text NOT NULL,
    key text NOT NULL,
    retry_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT sys_business_cache_pending_kind_check CHECK (kind IN ('parameter', 'dict')),
    CONSTRAINT sys_business_cache_pending_pkey PRIMARY KEY (kind, key)
);

CREATE INDEX sys_business_cache_pending_retry_idx ON sys_business_cache_pending (retry_at, kind, key);
