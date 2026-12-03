-- +goose Up
CREATE TABLE sys_org (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id bigint REFERENCES sys_org(id),
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sys_org_parent_sort_idx ON sys_org (parent_id, sort_order, id);

CREATE TABLE sys_user (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES sys_org(id),
    username text NOT NULL UNIQUE,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    session_version bigint NOT NULL DEFAULT 1 CHECK (session_version > 0),
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sys_user_org_idx ON sys_user (org_id, id);

CREATE TABLE sys_role (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    scope_type text NOT NULL CHECK (scope_type IN ('ALL', 'ORG', 'ORG_TREE', 'CUSTOM')),
    include_descendants boolean NOT NULL DEFAULT false CHECK (scope_type = 'CUSTOM' OR NOT include_descendants),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sys_user_role (
    user_id bigint NOT NULL REFERENCES sys_user(id),
    role_id bigint NOT NULL REFERENCES sys_role(id),
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX sys_user_role_role_idx ON sys_user_role (role_id, user_id);

CREATE TABLE sys_role_org (
    role_id bigint NOT NULL REFERENCES sys_role(id),
    org_id bigint NOT NULL REFERENCES sys_org(id),
    PRIMARY KEY (role_id, org_id)
);
CREATE INDEX sys_role_org_org_idx ON sys_role_org (org_id, role_id);

CREATE TABLE auth_policy_revision (
    id smallint PRIMARY KEY CHECK (id = 1),
    revision bigint NOT NULL CHECK (revision > 0)
);
INSERT INTO auth_policy_revision (id, revision) VALUES (1, 1);

CREATE TABLE sys_setup_state (
    id smallint PRIMARY KEY CHECK (id = 1),
    initialized_at timestamptz
);
INSERT INTO sys_setup_state (id) VALUES (1);
INSERT INTO sys_role (code, name, scope_type) VALUES ('SUPER_ADMIN', '超级管理员', 'ALL');

-- +goose Down
DROP TABLE sys_setup_state;
DROP TABLE auth_policy_revision;
DROP TABLE sys_role_org;
DROP TABLE sys_user_role;
DROP TABLE sys_role;
DROP TABLE sys_user;
DROP TABLE sys_org;
