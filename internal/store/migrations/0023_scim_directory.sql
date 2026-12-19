CREATE TABLE scim_users (
    id           text        PRIMARY KEY,
    user_name    text        NOT NULL,
    external_id  text        NOT NULL DEFAULT '',
    display_name text        NOT NULL DEFAULT '',
    given_name   text        NOT NULL DEFAULT '',
    family_name  text        NOT NULL DEFAULT '',
    emails       jsonb       NOT NULL DEFAULT '[]',
    keys         text[]      NOT NULL DEFAULT '{}',
    blocked      text[]      NOT NULL DEFAULT '{}',
    active       boolean     NOT NULL DEFAULT true,
    version      integer     NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL,
    modified_at  timestamptz NOT NULL,
    CHECK (jsonb_typeof(emails) = 'array'),
    CHECK (octet_length(user_name) BETWEEN 1 AND 512)
);
CREATE UNIQUE INDEX scim_users_user_name_idx ON scim_users (lower(user_name));
CREATE INDEX scim_users_external_id_idx ON scim_users (lower(external_id)) WHERE external_id <> '';
CREATE INDEX scim_users_keys_idx ON scim_users USING gin (keys);
CREATE INDEX scim_users_order_idx ON scim_users (created_at, id);

ALTER TABLE scim_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE scim_users FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON scim_users
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON scim_users TO mitoshi_app;

CREATE TABLE scim_groups (
    id           text        PRIMARY KEY,
    display_name text        NOT NULL,
    external_id  text        NOT NULL DEFAULT '',
    version      integer     NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL,
    modified_at  timestamptz NOT NULL,
    CHECK (octet_length(display_name) BETWEEN 1 AND 512)
);
CREATE UNIQUE INDEX scim_groups_display_name_idx ON scim_groups (lower(display_name));
CREATE INDEX scim_groups_external_id_idx ON scim_groups (lower(external_id)) WHERE external_id <> '';
CREATE INDEX scim_groups_order_idx ON scim_groups (created_at, id);

ALTER TABLE scim_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE scim_groups FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON scim_groups
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON scim_groups TO mitoshi_app;

CREATE TABLE scim_group_members (
    group_id text NOT NULL REFERENCES scim_groups (id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES scim_users (id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX scim_group_members_user_idx ON scim_group_members (user_id);

ALTER TABLE scim_group_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE scim_group_members FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON scim_group_members
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON scim_group_members TO mitoshi_app;
