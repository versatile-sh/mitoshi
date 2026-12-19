ALTER TABLE audit_head FORCE ROW LEVEL SECURITY;

CREATE POLICY audit_head_owner ON audit_head
    USING (audit_is_owner())
    WITH CHECK (audit_is_owner());
