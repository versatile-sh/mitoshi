ALTER TABLE test_quarantine
    ADD COLUMN stack text NOT NULL DEFAULT '',
    ADD COLUMN until timestamptz;
