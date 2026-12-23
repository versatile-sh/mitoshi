ALTER TABLE identity_links ADD COLUMN issuer text NOT NULL DEFAULT '';
ALTER TABLE identity_links DROP CONSTRAINT identity_links_pkey;
ALTER TABLE identity_links ADD PRIMARY KEY (issuer, sub);
