-- Revert billing v3. Restores the pre-v3 schema shape (legacy credit-denominated pricing).
DROP TABLE IF EXISTS mcp_tools;

ALTER TABLE request_logs DROP COLUMN IF EXISTS cost_credits_micro;
ALTER TABLE request_logs DROP COLUMN IF EXISTS cost_cny_micro;
ALTER TABLE request_logs DROP COLUMN IF EXISTS billing_unit;
ALTER TABLE billing_transactions DROP COLUMN IF EXISTS cost_credits_micro;
ALTER TABLE billing_transactions DROP COLUMN IF EXISTS cost_cny_micro;
ALTER TABLE billing_transactions DROP COLUMN IF EXISTS billing_unit;
ALTER TABLE usage_requests DROP COLUMN IF EXISTS cost_credits_micro;
ALTER TABLE usage_requests DROP COLUMN IF EXISTS cost_cny_micro;
ALTER TABLE usage_requests DROP COLUMN IF EXISTS billing_unit;

ALTER TABLE quota_accounts DROP CONSTRAINT IF EXISTS quota_accounts_unit_check;
ALTER TABLE quota_accounts DROP COLUMN IF EXISTS unit;

ALTER TABLE model_price_versions
  DROP COLUMN IF EXISTS input_price_micro_yuan_per_million,
  DROP COLUMN IF EXISTS output_price_micro_yuan_per_million,
  DROP COLUMN IF EXISTS cache_read_price_micro_yuan_per_million,
  DROP COLUMN IF EXISTS cache_write_price_micro_yuan_per_million,
  DROP COLUMN IF EXISTS input_credit_coeff_micro,
  DROP COLUMN IF EXISTS cached_input_credit_coeff_micro,
  DROP COLUMN IF EXISTS output_credit_coeff_micro;
ALTER TABLE model_price_versions
  ADD COLUMN input_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN output_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN cache_read_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN cache_write_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN tool_micro_credits_per_million BIGINT NOT NULL DEFAULT 0;

CREATE TABLE model_prices (
    model TEXT PRIMARY KEY,
    input_credits_per_1k BIGINT NOT NULL DEFAULT 0,
    output_credits_per_1k BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE plan_entitlements (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    period_type TEXT NOT NULL,
    credits BIGINT NOT NULL CHECK (credits >= 0),
    CONSTRAINT plan_entitlements_unique UNIQUE (plan_id, period_type)
);
CREATE TABLE user_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id BIGINT NOT NULL REFERENCES plans(id),
    status TEXT NOT NULL DEFAULT 'active',
    starts_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX user_subscriptions_active_unique ON user_subscriptions(user_id) WHERE status = 'active';
CREATE TABLE entitlement_balances (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    period_type TEXT NOT NULL,
    period_start TIMESTAMPTZ NOT NULL,
    reset_at TIMESTAMPTZ NOT NULL,
    total_credits BIGINT NOT NULL CHECK (total_credits >= 0),
    remaining_credits BIGINT NOT NULL CHECK (remaining_credits >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT entitlement_period_unique UNIQUE (user_id, period_type, period_start)
);
CREATE TABLE booster_packs (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    total_credits BIGINT NOT NULL CHECK (total_credits > 0),
    remaining_credits BIGINT NOT NULL CHECK (remaining_credits >= 0),
    status TEXT NOT NULL DEFAULT 'active',
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE seat_quotas (
    id BIGSERIAL PRIMARY KEY,
    seat_id BIGINT NOT NULL REFERENCES seats(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    period_type TEXT NOT NULL,
    period_start TIMESTAMPTZ NOT NULL,
    reset_at TIMESTAMPTZ NOT NULL,
    total_credits BIGINT NOT NULL CHECK (total_credits >= 0),
    remaining_credits BIGINT NOT NULL CHECK (remaining_credits >= 0),
    CONSTRAINT seat_quota_period_unique UNIQUE (seat_id, period_type, period_start)
);
CREATE TABLE balances (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    cash_credits BIGINT NOT NULL DEFAULT 0,
    grant_credits BIGINT NOT NULL DEFAULT 0,
    frozen_credits BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE plans ADD COLUMN IF NOT EXISTS price_credits BIGINT NOT NULL DEFAULT 0;
