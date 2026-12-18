CREATE TABLE ai_conversations (
    id         text        PRIMARY KEY,
    tenant     text        NOT NULL,
    owner      text        NOT NULL,
    title      text        NOT NULL DEFAULT '',
    context    jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CHECK (id ~ '^[0-9a-f]{32}$'),
    CHECK (octet_length(owner) BETWEEN 1 AND 512),
    CHECK (octet_length(title) <= 120),
    CHECK (jsonb_typeof(context) = 'object')
);
CREATE INDEX ai_conversations_owner_idx ON ai_conversations (tenant, owner, updated_at DESC);
CREATE INDEX ai_conversations_updated_idx ON ai_conversations (tenant, updated_at);

CREATE TABLE ai_messages (
    tenant          text        NOT NULL,
    conversation_id text        NOT NULL REFERENCES ai_conversations (id) ON DELETE CASCADE,
    seq             integer     NOT NULL,
    role            text        NOT NULL,
    parts           jsonb       NOT NULL,
    provider_blocks jsonb,
    model           text        NOT NULL DEFAULT '',
    tokens_in       integer     NOT NULL DEFAULT 0,
    tokens_out      integer     NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL,
    PRIMARY KEY (conversation_id, seq),
    CHECK (role IN ('user', 'assistant')),
    CHECK (jsonb_typeof(parts) = 'array'),
    CHECK (octet_length(parts::text) <= 262144)
);
CREATE INDEX ai_messages_created_idx ON ai_messages (tenant, created_at);

CREATE TABLE ai_usage (
    tenant          text   NOT NULL,
    owner           text   NOT NULL,
    day             date   NOT NULL,
    model           text   NOT NULL,
    input           bigint NOT NULL DEFAULT 0,
    output          bigint NOT NULL DEFAULT 0,
    cache_read      bigint NOT NULL DEFAULT 0,
    cost_micro_usd  bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant, day, owner, model),
    CHECK (input >= 0 AND output >= 0 AND cache_read >= 0 AND cost_micro_usd >= 0)
);

CREATE TABLE ai_turns (
    id          text        PRIMARY KEY,
    tenant      text        NOT NULL,
    owner       text        NOT NULL,
    state       text        NOT NULL DEFAULT 'active',
    lease_until timestamptz NOT NULL,
    CHECK (state = 'active')
);
CREATE INDEX ai_turns_owner_idx ON ai_turns (tenant, owner, lease_until);

ALTER TABLE ai_conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_conversations
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE ai_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_messages
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE ai_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_usage FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_usage
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE ai_turns ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_turns FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_turns
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON ai_conversations, ai_messages, ai_usage, ai_turns FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON ai_conversations TO mitoshi_app;
GRANT SELECT, INSERT, DELETE ON ai_messages TO mitoshi_app;
GRANT SELECT, INSERT, UPDATE ON ai_usage TO mitoshi_app;
GRANT SELECT, INSERT, DELETE ON ai_turns TO mitoshi_app;
