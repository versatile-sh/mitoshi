SELECT set_config('app.tenant', '_system', true);

ALTER TABLE sessions ADD COLUMN provider     text        NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN provider_sid text        NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN opened       timestamptz NOT NULL DEFAULT now();
ALTER TABLE sessions ADD COLUMN hint_enc     bytea;

UPDATE sessions SET provider = data->>'provider' WHERE data ? 'cap' AND data->>'provider' <> 'github';
UPDATE sessions SET opened = (data->>'since')::timestamptz WHERE data ? 'since';

CREATE INDEX sessions_provider_idx ON sessions (provider, provider_sid) WHERE provider <> '';
