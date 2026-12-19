ALTER TABLE runs ADD COLUMN rev bigint NOT NULL DEFAULT 1;
ALTER TABLE runs ADD COLUMN github_updated_at timestamptz NOT NULL DEFAULT '-infinity';

UPDATE runs SET github_updated_at = (data->>'updated_at')::timestamptz WHERE data ? 'updated_at';

ALTER TABLE runs ADD CONSTRAINT runs_rev_positive CHECK (rev >= 1);
