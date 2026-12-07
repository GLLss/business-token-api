-- Billing v3: models priced in CNY per million tokens (API mode) with per-model credit
-- deduction coefficients (Coding Plan / Token Plan credits base). No legacy compatibility.

-- 1. Price versions: CNY prices + credit coefficients. Old credit-denominated pricing is dropped.
ALTER TABLE model_price_versions
  DROP COLUMN IF EXISTS input_micro_credits_per_million,
  DROP COLUMN IF EXISTS output_micro_credits_per_million,
  DROP COLUMN IF EXISTS cache_read_micro_credits_per_million,
  DROP COLUMN IF EXISTS cache_write_micro_credits_per_million,
  DROP COLUMN IF EXISTS tool_micro_credits_per_million;
ALTER TABLE model_price_versions
  ADD COLUMN input_price_micro_yuan_per_million BIGINT NOT NULL DEFAULT 0
    CHECK (input_price_micro_yuan_per_million >= 0),
  ADD COLUMN output_price_micro_yuan_per_million BIGINT NOT NULL DEFAULT 0
    CHECK (output_price_micro_yuan_per_million >= 0),
  ADD COLUMN cache_read_price_micro_yuan_per_million BIGINT NOT NULL DEFAULT 0
    CHECK (cache_read_price_micro_yuan_per_million >= 0),
  ADD COLUMN cache_write_price_micro_yuan_per_million BIGINT NOT NULL DEFAULT 0
    CHECK (cache_write_price_micro_yuan_per_million >= 0),
  ADD COLUMN input_credit_coeff_micro BIGINT NOT NULL DEFAULT 0
    CHECK (input_credit_coeff_micro >= 0),
  ADD COLUMN cached_input_credit_coeff_micro BIGINT NOT NULL DEFAULT 0
    CHECK (cached_input_credit_coeff_micro >= 0),
  ADD COLUMN output_credit_coeff_micro BIGINT NOT NULL DEFAULT 0
    CHECK (output_credit_coeff_micro >= 0);
COMMENT ON COLUMN model_price_versions.input_price_micro_yuan_per_million IS 'CNY per million tokens, stored as micro yuan (1e-6 CNY)';
COMMENT ON COLUMN model_price_versions.input_credit_coeff_micro IS 'credits per 10k tokens, stored as coeff x 1e6';
COMMENT ON COLUMN model_price_versions.cached_input_credit_coeff_micro IS 'credits per 10k cached tokens, stored as coeff x 1e6';
COMMENT ON COLUMN model_price_versions.output_credit_coeff_micro IS 'credits per 10k output tokens, stored as coeff x 1e6';

-- 2. MCP tools: billable per call, credits coeff follows the output coefficient semantics.
CREATE TABLE mcp_tools (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL DEFAULT '',
    price_cny_micro_per_call BIGINT NOT NULL DEFAULT 0 CHECK (price_cny_micro_per_call >= 0),
    output_credit_coeff_micro BIGINT NOT NULL DEFAULT 0 CHECK (output_credit_coeff_micro >= 0),
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT mcp_tools_status_check CHECK (status IN ('active','disabled'))
);
INSERT INTO mcp_tools(name,display_name,price_cny_micro_per_call,output_credit_coeff_micro) VALUES
    ('web_search','联网搜索',30000,1200000),
    ('web_reader','网页读取',30000,1200000),
    ('repo_reader','开源仓库',30000,1200000)
ON CONFLICT (name) DO NOTHING;

-- 3. Quota accounts gain an explicit billing unit: cash balances hold CNY, plan entitlements hold credits.
ALTER TABLE quota_accounts ADD COLUMN unit TEXT NOT NULL DEFAULT 'credit';
UPDATE quota_accounts SET unit='cny' WHERE source_type='balance';
ALTER TABLE quota_accounts ADD CONSTRAINT quota_accounts_unit_check CHECK (
    unit IN ('cny','credit')
    AND ((source_type='balance' AND unit='cny') OR (source_type <> 'balance' AND unit='credit'))
);

-- 4. Usage and billing records carry both cost dimensions.
ALTER TABLE usage_requests
  ADD COLUMN billing_unit TEXT NOT NULL DEFAULT 'credit' CHECK (billing_unit IN ('cny','credit')),
  ADD COLUMN cost_cny_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_cny_micro >= 0),
  ADD COLUMN cost_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_credits_micro >= 0);
ALTER TABLE billing_transactions
  ADD COLUMN billing_unit TEXT NOT NULL DEFAULT 'credit' CHECK (billing_unit IN ('cny','credit')),
  ADD COLUMN cost_cny_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_cny_micro >= 0),
  ADD COLUMN cost_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_credits_micro >= 0);
ALTER TABLE request_logs
  ADD COLUMN billing_unit TEXT NOT NULL DEFAULT 'credit' CHECK (billing_unit IN ('cny','credit')),
  ADD COLUMN cost_cny_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_cny_micro >= 0),
  ADD COLUMN cost_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (cost_credits_micro >= 0);

-- 5. Retire legacy entitlement/balance systems (billing unit now canonical in quota_accounts).
DROP TABLE IF EXISTS seat_quotas;
DROP TABLE IF EXISTS booster_packs;
DROP TABLE IF EXISTS entitlement_balances;
DROP TABLE IF EXISTS user_subscriptions;
DROP TABLE IF EXISTS plan_entitlements;
DROP TABLE IF EXISTS model_prices;
DROP TABLE IF EXISTS balances;
ALTER TABLE plans DROP COLUMN IF EXISTS price_credits;

-- 6. Seed demo models with image-exact coefficients and coherent CNY prices.
INSERT INTO models(name,display_name,status,monthly_quota_tokens) VALUES
    ('glm-5-4','GLM-5.4','active',200000000),
    ('glm-5-3','GLM-5.3','active',200000000),
    ('glm-5-3-flash','GLM-5.3-Flash','active',300000000),
    ('minimax-m4','MiniMax-M4','active',200000000),
    ('minimax-m3-1-flash','MiniMax-M3.1-Flash','active',300000000)
ON CONFLICT (name) DO NOTHING;

UPDATE model_price_versions SET status='retired' WHERE status='active';

WITH pricing(model, input_cny, output_cny, cache_read_cny, cache_write_cny, input_coeff, cached_coeff, output_coeff) AS (
    VALUES
        ('glm-5-4',          8.00, 32.00, 1.60, 16.00, 4.6, 1.1, 16),
        ('glm-5-3',         12.00, 48.00, 2.40, 24.00, 6.9, 1.7, 24),
        ('glm-5-3-flash',    1.00,  4.00, 0.20,  2.00, 1.15, 0.28, 4),
        ('minimax-m4',       5.00, 20.00, 0.30,  5.00, 4.0, 0.25, 16),
        ('minimax-m3-1-flash', 1.00, 4.00, 0.10, 1.00, 1.0, 0.10, 4),
        ('gpt-4o-mini',      1.50,  6.00, 0.15,  1.50, 2.0, 0.50, 8),
        ('gpt-4o',          10.00, 40.00, 2.00, 10.00, 8.0, 2.00, 32),
        ('claude-3-5-sonnet', 21.00, 105.00, 2.10, 21.00, 16.0, 4.00, 80),
        ('qwen-max',         6.00, 24.00, 1.20,  6.00, 5.0, 1.00, 20),
        ('deepseek-v3',      2.00,  8.00, 0.40,  2.00, 2.0, 0.50, 8),
        ('glm-4-plus',      20.00, 80.00, 4.00, 20.00, 16.0, 4.00, 64)
)
INSERT INTO model_price_versions(model,version_no,status,reason,created_by,
    input_price_micro_yuan_per_million,output_price_micro_yuan_per_million,
    cache_read_price_micro_yuan_per_million,cache_write_price_micro_yuan_per_million,
    input_credit_coeff_micro,cached_input_credit_coeff_micro,output_credit_coeff_micro)
SELECT model,1,'active','billing v3 seed: CNY pricing + credit coefficients',
    (SELECT id FROM internal_users ORDER BY id LIMIT 1),
    (input_cny*1000000)::bigint,(output_cny*1000000)::bigint,
    (cache_read_cny*1000000)::bigint,(cache_write_cny*1000000)::bigint,
    (input_coeff*1000000)::bigint,(cached_coeff*1000000)::bigint,(output_coeff*1000000)::bigint
FROM pricing
ON CONFLICT (model,version_no) DO UPDATE SET
    status='active',published_at=now(),
    input_price_micro_yuan_per_million=EXCLUDED.input_price_micro_yuan_per_million,
    output_price_micro_yuan_per_million=EXCLUDED.output_price_micro_yuan_per_million,
    cache_read_price_micro_yuan_per_million=EXCLUDED.cache_read_price_micro_yuan_per_million,
    cache_write_price_micro_yuan_per_million=EXCLUDED.cache_write_price_micro_yuan_per_million,
    input_credit_coeff_micro=EXCLUDED.input_credit_coeff_micro,
    cached_input_credit_coeff_micro=EXCLUDED.cached_input_credit_coeff_micro,
    output_credit_coeff_micro=EXCLUDED.output_credit_coeff_micro;
