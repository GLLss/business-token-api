-- Phone-first accounts: the phone number is the globally unique account key.
-- Email becomes optional. Org admins may allocate seats to unregistered
-- phones, which creates a pending account; it is activated when the person
-- registers with the same phone number.
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
ALTER TABLE users ADD COLUMN phone TEXT;
CREATE UNIQUE INDEX users_phone_unique_idx ON users(phone) WHERE phone IS NOT NULL AND phone <> '';
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('active','suspended','disabled','pending'));

-- Org-scoped member identity: display name/email shown inside an organization
-- may differ from the account's own profile (per-enterprise values).
ALTER TABLE org_users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE org_users ADD COLUMN email TEXT NOT NULL DEFAULT '';
