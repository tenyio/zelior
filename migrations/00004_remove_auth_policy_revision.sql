-- +goose Up
DROP TABLE auth_policy_revision;

-- +goose Down
CREATE TABLE auth_policy_revision (
    id smallint PRIMARY KEY CHECK (id = 1),
    revision bigint NOT NULL CHECK (revision > 0)
);
INSERT INTO auth_policy_revision (id, revision) VALUES (1, 1);
