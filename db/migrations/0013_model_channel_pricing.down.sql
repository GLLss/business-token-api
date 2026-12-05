ALTER TABLE usage_requests
    DROP CONSTRAINT IF EXISTS usage_requests_protocol_check;
DROP INDEX IF EXISTS usage_requests_protocol_idx;
DROP INDEX IF EXISTS usage_requests_binding_idx;
ALTER TABLE usage_requests
    DROP COLUMN IF EXISTS model_snapshot,
    DROP COLUMN IF EXISTS cache_write_tokens,
    DROP COLUMN IF EXISTS ratio_micro,
    DROP COLUMN IF EXISTS price_version_id,
    DROP COLUMN IF EXISTS binding_id,
    DROP COLUMN IF EXISTS channel_id,
    DROP COLUMN IF EXISTS protocol;

DROP INDEX IF EXISTS model_price_versions_one_active_idx;
ALTER TABLE model_price_versions
    ADD COLUMN input_credits_per_1k BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN output_credits_per_1k BIGINT NOT NULL DEFAULT 0;
UPDATE model_price_versions SET
    input_credits_per_1k=input_micro_credits_per_million/1000000000,
    output_credits_per_1k=output_micro_credits_per_million/1000000000;
ALTER TABLE model_price_versions RENAME COLUMN cache_read_micro_credits_per_million TO cache_micro_credits_per_million;
ALTER TABLE model_price_versions
    DROP CONSTRAINT IF EXISTS model_price_versions_model_version_unique;
DROP INDEX IF EXISTS model_price_versions_one_active_idx;
ALTER TABLE model_price_versions
    DROP COLUMN IF EXISTS effective_at,
    DROP COLUMN IF EXISTS cache_write_micro_credits_per_million,
    DROP COLUMN IF EXISTS version_no;
ALTER TABLE model_price_versions DROP CONSTRAINT IF EXISTS model_price_version_status_check;
UPDATE model_price_versions SET status='published' WHERE status='active';
UPDATE model_price_versions SET status='draft' WHERE status='retired';
ALTER TABLE model_price_versions
    ADD CONSTRAINT price_version_status_check CHECK (status IN ('draft','approved','rejected','published'));
ALTER TABLE model_price_versions RENAME TO price_versions;

DROP TABLE IF EXISTS model_channel_bindings;
DROP INDEX IF EXISTS channels_code_unique;
ALTER TABLE channels
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS api_key_encoding,
    DROP COLUMN IF EXISTS api_key_last4,
    DROP COLUMN IF EXISTS code;
ALTER TABLE channels RENAME TO model_channels;
ALTER TABLE models
    DROP CONSTRAINT IF EXISTS models_protocol_check;
ALTER TABLE models
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS protocols,
    DROP COLUMN IF EXISTS display_name;
