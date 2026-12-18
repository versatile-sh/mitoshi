DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'va_app')
       AND NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN
        ALTER ROLE va_app RENAME TO mitoshi_app;
    ELSIF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN
        CREATE ROLE mitoshi_app NOLOGIN;
    END IF;
END
$$;
