DROP TABLE IF EXISTS operation_audits;
ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS api_keys_type_check;
ALTER TABLE api_keys DROP COLUMN IF EXISTS rotated_at;
ALTER TABLE api_keys DROP COLUMN IF EXISTS last_used_at;
ALTER TABLE api_keys DROP COLUMN IF EXISTS expires_at;
ALTER TABLE api_keys DROP COLUMN IF EXISTS rate_limit_per_minute;
ALTER TABLE api_keys DROP COLUMN IF EXISTS allowed_models;
ALTER TABLE api_keys DROP COLUMN IF EXISTS key_type;
