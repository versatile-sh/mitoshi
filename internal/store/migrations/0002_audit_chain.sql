ALTER TABLE audit ADD COLUMN prev_hash text NOT NULL DEFAULT '';
ALTER TABLE audit ADD COLUMN hash text NOT NULL DEFAULT '';

CREATE INDEX audit_tenant_id_idx ON audit (tenant, id);
CREATE INDEX audit_t_idx ON audit (t);

CREATE OR REPLACE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('app.audit_prune', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit is append-only';
END
$$;

CREATE POLICY audit_prune ON audit FOR DELETE
    USING (current_setting('app.tenant', true) = '*');

GRANT DELETE ON audit TO va_app;
