-- +goose Up
LOCK TABLE open_auth_code IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM open_auth_code WHERE expires_at > clock_timestamp()) THEN
        RAISE EXCEPTION 'legacy authorization codes are still active; wait for them to expire before retrying';
    END IF;
END;
$$;
-- +goose StatementEnd
DROP TABLE open_auth_code;

-- +goose Down
CREATE TABLE open_auth_code (
    digest text PRIMARY KEY,
    client_id bigint NOT NULL REFERENCES open_client(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES sys_user(id) ON DELETE CASCADE,
    session_version bigint NOT NULL,
    client_version bigint NOT NULL,
    redirect_uri text NOT NULL,
    scopes text NOT NULL,
    nonce text NOT NULL,
    challenge text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX open_auth_code_expiry_idx ON open_auth_code (expires_at);
CREATE INDEX open_auth_code_client_idx ON open_auth_code (client_id);
