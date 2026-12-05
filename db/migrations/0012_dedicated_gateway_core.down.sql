DROP TABLE IF EXISTS runtime_config_snapshots CASCADE;
DROP TABLE IF EXISTS contract_sync_events CASCADE;
DROP TABLE IF EXISTS outbox_events CASCADE;
DROP TABLE IF EXISTS billing_transactions CASCADE;
DROP TABLE IF EXISTS usage_requests CASCADE;
DROP TABLE IF EXISTS quota_frozen_records CASCADE;
DROP TABLE IF EXISTS quota_accounts CASCADE;

ALTER TABLE routing_rules DROP COLUMN IF EXISTS compliance_region;
ALTER TABLE routing_rules DROP COLUMN IF EXISTS gray_percent;
ALTER TABLE routing_rules DROP COLUMN IF EXISTS fallback_channel_id;
ALTER TABLE routing_rules DROP COLUMN IF EXISTS upstream_model;

ALTER TABLE model_channels DROP COLUMN IF EXISTS enabled;
ALTER TABLE model_channels DROP COLUMN IF EXISTS region;
ALTER TABLE model_channels DROP COLUMN IF EXISTS cost_factor_micro;
ALTER TABLE model_channels DROP COLUMN IF EXISTS priority;
ALTER TABLE model_channels DROP COLUMN IF EXISTS upstream_model_prefix;
ALTER TABLE model_channels DROP COLUMN IF EXISTS api_key;

DROP TABLE IF EXISTS ratio_versions CASCADE;

ALTER TABLE price_versions
    DROP COLUMN IF EXISTS ratio_version,
    DROP COLUMN IF EXISTS tool_micro_credits_per_million,
    DROP COLUMN IF EXISTS cache_micro_credits_per_million,
    DROP COLUMN IF EXISTS output_micro_credits_per_million,
    DROP COLUMN IF EXISTS input_micro_credits_per_million;
ALTER TABLE model_prices
    DROP COLUMN IF EXISTS tool_micro_credits_per_million,
    DROP COLUMN IF EXISTS cache_micro_credits_per_million,
    DROP COLUMN IF EXISTS output_micro_credits_per_million,
    DROP COLUMN IF EXISTS input_micro_credits_per_million;

ALTER TABLE models
    DROP COLUMN IF EXISTS supports_multimodal,
    DROP COLUMN IF EXISTS supports_tools,
    DROP COLUMN IF EXISTS supports_stream,
    DROP COLUMN IF EXISTS context_window,
    DROP COLUMN IF EXISTS upstream_model;

DROP INDEX IF EXISTS request_logs_org_created_idx;
DROP INDEX IF EXISTS api_keys_user_idx;
DROP INDEX IF EXISTS api_keys_org_idx;
DROP INDEX IF EXISTS api_keys_seat_idx;
ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS api_keys_idempotency_unique;

ALTER TABLE request_logs
    DROP COLUMN IF EXISTS idempotency_key,
    DROP COLUMN IF EXISTS billing_status,
    DROP COLUMN IF EXISTS ratio_snapshot,
    DROP COLUMN IF EXISTS price_snapshot,
    DROP COLUMN IF EXISTS route_snapshot,
    DROP COLUMN IF EXISTS ratio_version,
    DROP COLUMN IF EXISTS price_version,
    DROP COLUMN IF EXISTS final_micro_credits,
    DROP COLUMN IF EXISTS base_micro_credits,
    DROP COLUMN IF EXISTS output_micro_credits,
    DROP COLUMN IF EXISTS input_micro_credits,
    DROP COLUMN IF EXISTS tool_tokens,
    DROP COLUMN IF EXISTS cached_tokens,
    DROP COLUMN IF EXISTS upstream_model,
    DROP COLUMN IF EXISTS project_id,
    DROP COLUMN IF EXISTS seat_id,
    DROP COLUMN IF EXISTS org_id;

DROP TABLE IF EXISTS seat_bindings CASCADE;
ALTER TABLE api_keys
    DROP CONSTRAINT IF EXISTS api_keys_seat_scope_fk,
    DROP CONSTRAINT IF EXISTS api_keys_organization_member_fk,
    DROP CONSTRAINT IF EXISTS api_keys_organization_scope_check;
ALTER TABLE seats
    DROP CONSTRAINT IF EXISTS seats_organization_user_fk,
    DROP CONSTRAINT IF EXISTS seats_org_id_fkey,
    DROP CONSTRAINT IF EXISTS seats_type_check;
DROP INDEX IF EXISTS seats_id_org_idx;

ALTER TABLE seats
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS effective_at,
    DROP COLUMN IF EXISTS concurrency_limit,
    DROP COLUMN IF EXISTS rate_limit_tpm,
    DROP COLUMN IF EXISTS rate_limit_per_minute,
    DROP COLUMN IF EXISTS rate_limit_per_second,
    DROP COLUMN IF EXISTS project_id,
    DROP COLUMN IF EXISTS seat_type,
    DROP COLUMN IF EXISTS org_id;

ALTER TABLE api_keys
    DROP COLUMN IF EXISTS idempotency_key,
    DROP COLUMN IF EXISTS quota_micro_credits,
    DROP COLUMN IF EXISTS concurrency_limit,
    DROP COLUMN IF EXISTS rate_limit_tpm,
    DROP COLUMN IF EXISTS rate_limit_per_second,
    DROP COLUMN IF EXISTS project_id,
    DROP COLUMN IF EXISTS seat_id,
    DROP COLUMN IF EXISTS org_id;

DROP TABLE IF EXISTS org_settings CASCADE;
DROP TABLE IF EXISTS risk_controls CASCADE;
DROP TABLE IF EXISTS org_access_rules CASCADE;
DROP TABLE IF EXISTS org_users CASCADE;
DROP TABLE IF EXISTS contracts CASCADE;
ALTER TABLE users
    DROP COLUMN IF EXISTS concurrency_limit,
    DROP COLUMN IF EXISTS rate_limit_tpm,
    DROP COLUMN IF EXISTS rate_limit_per_minute,
    DROP COLUMN IF EXISTS rate_limit_per_second;
DROP TABLE IF EXISTS organizations CASCADE;
