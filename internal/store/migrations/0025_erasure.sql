GRANT DELETE ON ai_usage TO mitoshi_app;

ALTER TABLE audit ADD COLUMN actor_ref text NOT NULL DEFAULT '';
ALTER TABLE audit ADD COLUMN redacted boolean NOT NULL DEFAULT false;

CREATE TABLE audit_actors (
    tenant     text        NOT NULL,
    actor      text        NOT NULL,
    salt       bytea       NOT NULL,
    ref        text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, actor),
    UNIQUE (tenant, ref),
    CHECK (octet_length(salt) = 16),
    CHECK (ref ~ '^[0-9a-f]{64}$')
);

ALTER TABLE audit_actors ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_actors FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_actors
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON audit_actors FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON audit_actors TO mitoshi_app;

CREATE OR REPLACE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('app.audit_prune', true) = 'on' AND audit_is_owner() THEN
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' AND current_setting('app.audit_redact', true) = 'on' AND audit_is_owner()
        AND NEW.id = OLD.id AND NEW.tenant = OLD.tenant AND NEW.t = OLD.t
        AND NEW.action = OLD.action AND NEW.target = OLD.target AND NEW.detail = OLD.detail
        AND NEW.prev_hash = OLD.prev_hash AND NEW.hash = OLD.hash
        AND (OLD.actor_ref = '' OR OLD.actor_ref = NEW.actor_ref)
        AND NEW.actor = 'erased:' || left(NEW.actor_ref, 16) AND NEW.actor_ref ~ '^[0-9a-f]{64}$' THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'audit is append-only';
END
$$;

CREATE FUNCTION audit_actor_scan(p_exact text[], p_like text[]) RETURNS TABLE (tenant text, actor text, n bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT a.tenant, a.actor, count(*) FROM audit a
    WHERE lower(a.actor) = ANY (p_exact) OR lower(a.actor) LIKE ANY (p_like) GROUP BY a.tenant, a.actor
$$;
REVOKE ALL ON FUNCTION audit_actor_scan(text[], text[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_actor_scan(text[], text[]) TO mitoshi_app;

CREATE FUNCTION audit_redact_actor(p_tenant text, p_actor text, p_ref text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
    changed bigint;
BEGIN
    IF p_ref !~ '^[0-9a-f]{64}$' THEN
        RAISE EXCEPTION 'audit pseudonym must be 64 hex characters';
    END IF;
    PERFORM set_config('app.audit_redact', 'on', true);
    WITH done AS (
        UPDATE audit SET actor = 'erased:' || left(p_ref, 16), actor_ref = p_ref,
            redacted = redacted OR actor_ref = ''
        WHERE tenant = p_tenant AND actor = p_actor AND (actor_ref = '' OR actor_ref = p_ref)
        RETURNING 1
    )
    SELECT count(*) INTO changed FROM done;
    PERFORM set_config('app.audit_redact', 'off', true);
    RETURN changed;
END
$$;
REVOKE ALL ON FUNCTION audit_redact_actor(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_redact_actor(text, text, text) TO mitoshi_app;

CREATE FUNCTION settings_actor_scan(p_exact text[], p_like text[]) RETURNS TABLE (scope text, actor text, n bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT s.scope, s.actor, count(*) FROM settings_versions s
    WHERE lower(s.actor) = ANY (p_exact) OR lower(s.actor) LIKE ANY (p_like) GROUP BY s.scope, s.actor
$$;
REVOKE ALL ON FUNCTION settings_actor_scan(text[], text[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION settings_actor_scan(text[], text[]) TO mitoshi_app;

CREATE FUNCTION settings_redact_actor(p_scope text, p_actor text, p_pseudonym text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
    changed bigint;
BEGIN
    IF p_pseudonym !~ '^erased:[0-9a-f]{16}$' THEN
        RAISE EXCEPTION 'settings pseudonym must look like erased:<16 hex>';
    END IF;
    PERFORM set_config('app.tenant', CASE WHEN p_scope = '_global' THEN '_system' ELSE p_scope END, true);
    WITH done AS (
        UPDATE settings_versions SET actor = p_pseudonym WHERE scope = p_scope AND actor = p_actor RETURNING 1
    )
    SELECT count(*) INTO changed FROM done;
    RETURN changed;
END
$$;
REVOKE ALL ON FUNCTION settings_redact_actor(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION settings_redact_actor(text, text, text) TO mitoshi_app;

CREATE FUNCTION erase_tenant_settings(p_tenant text) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
    removed bigint;
BEGIN
    IF p_tenant IN ('', '_global', '_system', '*') THEN
        RAISE EXCEPTION 'settings of % cannot be erased', p_tenant;
    END IF;
    PERFORM set_config('app.tenant', p_tenant, true);
    WITH gone AS (DELETE FROM settings_versions WHERE scope = p_tenant RETURNING 1)
    SELECT count(*) INTO removed FROM gone;
    RETURN removed;
END
$$;
REVOKE ALL ON FUNCTION erase_tenant_settings(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION erase_tenant_settings(text) TO mitoshi_app;
