-- +goose Up
ALTER TABLE open_grant ADD COLUMN code_digest text;
CREATE UNIQUE INDEX open_grant_code_digest_idx ON open_grant (code_digest) WHERE code_digest IS NOT NULL;

-- +goose Down
DROP INDEX open_grant_code_digest_idx;
ALTER TABLE open_grant DROP COLUMN code_digest;
