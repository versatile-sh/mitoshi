CREATE TABLE server_beat (
    one  boolean     PRIMARY KEY DEFAULT true CHECK (one),
    n    bigint      NOT NULL DEFAULT 1,
    seen timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE server_beat ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_beat FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON server_beat
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));

REVOKE ALL ON server_beat FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON server_beat TO mitoshi_app;

CREATE FUNCTION audit_skip_ahead() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
    numbers text   := pg_get_serial_sequence('public.audit', 'id');
    ahead   bigint := (extract(epoch FROM clock_timestamp()) * 1000)::bigint;
BEGIN
    IF nextval(numbers) < ahead THEN
        PERFORM setval(numbers, ahead);
    END IF;
END
$$;
REVOKE ALL ON FUNCTION audit_skip_ahead() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_skip_ahead() TO mitoshi_app;
