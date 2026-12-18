CREATE TABLE user_preferences (
    user_key   text        PRIMARY KEY,
    data       jsonb       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (octet_length(user_key) = 64),
    CHECK (jsonb_typeof(data) = 'object'),
    CHECK (octet_length(data::text) <= 65536)
);

ALTER TABLE user_preferences ENABLE ROW LEVEL SECURITY;
ALTER TABLE user_preferences FORCE ROW LEVEL SECURITY;
CREATE POLICY user_isolation ON user_preferences
    USING (user_key = current_setting('app.user', true))
    WITH CHECK (user_key = current_setting('app.user', true));

REVOKE ALL ON user_preferences FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON user_preferences TO mitoshi_app;
