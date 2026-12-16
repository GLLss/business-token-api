ALTER TABLE org_users DROP COLUMN IF EXISTS email;
ALTER TABLE org_users DROP COLUMN IF EXISTS display_name;
UPDATE users SET status='disabled' WHERE status='pending';
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('active','suspended','disabled'));
DROP INDEX IF EXISTS users_phone_unique_idx;
ALTER TABLE users DROP COLUMN IF EXISTS phone;
UPDATE users SET email='legacy-'||id||'@invalid.local' WHERE email IS NULL OR email='';
ALTER TABLE users ALTER COLUMN email SET NOT NULL;
