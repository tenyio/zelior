-- +goose Up
CREATE TABLE open_application (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1
);

CREATE TABLE open_client (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    application_id bigint NOT NULL REFERENCES open_application(id),
    client_id text NOT NULL UNIQUE,
    kind text NOT NULL CHECK (kind IN ('DESKTOP', 'WEB', 'SPA')),
    name text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    redirect_uris jsonb NOT NULL,
    origins jsonb NOT NULL,
    scopes jsonb NOT NULL,
    dictionaries jsonb NOT NULL,
    secret_digest text NOT NULL,
    UNIQUE (application_id, name)
);
CREATE INDEX open_client_spa_origins_idx ON open_client USING gin (origins) WHERE kind = 'SPA' AND enabled;

CREATE TABLE open_subject (
    user_id bigint PRIMARY KEY REFERENCES sys_user(id) ON DELETE CASCADE,
    subject text NOT NULL UNIQUE
);

CREATE TABLE open_consent (
    user_id bigint NOT NULL REFERENCES sys_user(id) ON DELETE CASCADE,
    client_id bigint NOT NULL REFERENCES open_client(id),
    scopes text NOT NULL,
    PRIMARY KEY (user_id, client_id)
);

CREATE TABLE open_auth_code (
    digest text PRIMARY KEY,
    client_id bigint NOT NULL REFERENCES open_client(id),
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

CREATE TABLE open_grant (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id bigint NOT NULL REFERENCES open_client(id),
    user_id bigint NOT NULL REFERENCES sys_user(id) ON DELETE CASCADE,
    session_version bigint NOT NULL,
    scopes text NOT NULL,
    revoked boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX open_grant_client_idx ON open_grant (client_id, id);
CREATE INDEX open_grant_expiry_idx ON open_grant (expires_at);

CREATE TABLE open_token (
    digest text PRIMARY KEY,
    grant_id bigint NOT NULL REFERENCES open_grant(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('access', 'refresh')),
    used boolean NOT NULL DEFAULT false,
    expires_at timestamptz NOT NULL
);
CREATE INDEX open_token_grant_idx ON open_token (grant_id);
CREATE INDEX open_token_expiry_idx ON open_token (expires_at) WHERE kind = 'access';

WITH catalog AS (
    INSERT INTO sys_menu (kind, title, sort_order) VALUES ('CATALOG', '开发者接入', 40) RETURNING id
), page AS (
    INSERT INTO sys_menu (parent_id, kind, title, route_path, permission_code, icon)
    SELECT id, 'PAGE', '应用管理', '/open-applications', 'open:application:manage', 'blocks' FROM catalog RETURNING id
)
INSERT INTO sys_menu (parent_id, kind, title, permission_code)
SELECT id, 'BUTTON', '读取开放字典', 'open:dict:read' FROM page;

-- +goose Down
DELETE FROM sys_menu WHERE permission_code = 'open:dict:read';
DELETE FROM sys_menu WHERE permission_code = 'open:application:manage';
DELETE FROM sys_menu WHERE title = '开发者接入' AND kind = 'CATALOG'
    AND NOT EXISTS (SELECT 1 FROM sys_menu child WHERE child.parent_id = sys_menu.id);
DROP TABLE open_token, open_grant, open_auth_code, open_consent, open_subject, open_client, open_application;
