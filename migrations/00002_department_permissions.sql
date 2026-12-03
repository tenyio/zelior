-- +goose Up
CREATE TABLE sys_menu (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id bigint REFERENCES sys_menu(id),
    kind text NOT NULL CHECK (kind IN ('CATALOG', 'PAGE', 'BUTTON')),
    title text NOT NULL,
    route_path text,
    component text,
    permission_code text UNIQUE,
    sort_order integer NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'ENABLED' CHECK (status IN ('ENABLED', 'DISABLED')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sys_menu_parent_idx ON sys_menu (parent_id);

CREATE TABLE sys_role_menu (
    role_id bigint NOT NULL REFERENCES sys_role(id),
    menu_id bigint NOT NULL REFERENCES sys_menu(id),
    PRIMARY KEY (role_id, menu_id)
);
CREATE INDEX sys_role_menu_menu_idx ON sys_role_menu (menu_id, role_id);

CREATE TABLE sys_operation_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id text NOT NULL,
    actor_id bigint NOT NULL,
    org_id bigint NOT NULL,
    operation_code text NOT NULL,
    target_type text NOT NULL,
    target_id bigint,
    result text NOT NULL CHECK (result IN ('SUCCESS', 'FAILURE')),
    error_code text,
    duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sys_operation_log_created_idx ON sys_operation_log (created_at, id);
CREATE INDEX sys_operation_log_org_created_idx ON sys_operation_log (org_id, created_at, id);

-- +goose Down
DROP TABLE sys_operation_log;
DROP TABLE sys_role_menu;
DROP TABLE sys_menu;
