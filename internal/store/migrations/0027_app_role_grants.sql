DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN
        CREATE ROLE mitoshi_app NOLOGIN;
    END IF;
END
$$;

GRANT SELECT, INSERT, UPDATE, DELETE ON runs, samples, analyses TO mitoshi_app;
GRANT SELECT, INSERT, DELETE ON audit TO mitoshi_app;
