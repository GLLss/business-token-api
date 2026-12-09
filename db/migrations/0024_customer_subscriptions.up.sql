-- Commercial model v4: contracts move out of this system.
-- Balances and plan subscriptions are synced from the business system via
-- /internal/entitlement-events; this schema keeps subscription *records*
-- (Coding Plan and Token Plan carry different fields) and the canonical
-- quota ledger.

-- 1. API key groups: standard (CNY balance) / coding_plan / token_plan (credits).
ALTER TABLE api_keys DROP CONSTRAINT api_keys_type_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_type_check
    CHECK (key_type IN ('standard','coding_plan','token_plan'));
ALTER TABLE api_keys ADD CONSTRAINT api_keys_plan_scope_check
    CHECK (key_type = 'standard' OR org_id IS NOT NULL);

-- 2. Coding Plan subscriptions: seat-based fair-use windows (5h / weekly / monthly).
CREATE TABLE org_coding_plan_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    plan_id BIGINT REFERENCES plans(id),
    plan_version_id BIGINT REFERENCES plan_versions(id),
    external_id TEXT NOT NULL,
    tier TEXT NOT NULL DEFAULT 'standard',
    seat_count INTEGER NOT NULL DEFAULT 1 CHECK (seat_count > 0),
    five_hour_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (five_hour_credits_micro >= 0),
    weekly_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (weekly_credits_micro >= 0),
    monthly_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (monthly_credits_micro >= 0),
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT org_coding_plan_tier_check CHECK (tier IN ('basic','standard','advanced','flagship')),
    CONSTRAINT org_coding_plan_status_check CHECK (status IN ('active','suspended','expired','canceled')),
    CONSTRAINT org_coding_plan_org_external_unique UNIQUE (org_id, external_id)
);
CREATE UNIQUE INDEX org_coding_plan_active_unique
    ON org_coding_plan_subscriptions(org_id) WHERE status = 'active';

-- 3. Token Plan subscriptions: natural-month credit grants.
CREATE TABLE org_token_plan_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    plan_id BIGINT REFERENCES plans(id),
    plan_version_id BIGINT REFERENCES plan_versions(id),
    external_id TEXT NOT NULL,
    tier TEXT NOT NULL DEFAULT 'standard',
    seat_count INTEGER NOT NULL DEFAULT 1 CHECK (seat_count > 0),
    monthly_credits_micro BIGINT NOT NULL DEFAULT 0 CHECK (monthly_credits_micro >= 0),
    period_key TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT org_token_plan_tier_check CHECK (tier IN ('basic','standard','advanced','flagship')),
    CONSTRAINT org_token_plan_status_check CHECK (status IN ('active','suspended','expired','canceled')),
    CONSTRAINT org_token_plan_org_external_unique UNIQUE (org_id, external_id)
);
CREATE UNIQUE INDEX org_token_plan_active_unique
    ON org_token_plan_subscriptions(org_id) WHERE status = 'active';
CREATE INDEX org_token_plan_period_idx ON org_token_plan_subscriptions(org_id, period_key);

-- 4. Quota ledger no longer binds to contracts.
ALTER TABLE quota_accounts DROP COLUMN IF EXISTS contract_id;

-- 5. The sync channel becomes entitlement events (no contract semantics).
ALTER TABLE contract_sync_events RENAME TO entitlement_sync_events;
ALTER TABLE entitlement_sync_events DROP COLUMN IF EXISTS contract_id;
ALTER TABLE entitlement_sync_events DROP CONSTRAINT IF EXISTS contract_event_type_check;
ALTER TABLE entitlement_sync_events ADD CONSTRAINT entitlement_event_type_check
    CHECK (event_type IN ('balance_issue','package_issue','package_reset','seat_issue',
                          'coding_plan_subscribe','token_plan_subscribe',
                          'subscription_expire','entitlement_expire','status_change','usage_report'));

-- 6. Contracts are no longer stored in this system.
DROP TABLE IF EXISTS contracts;

-- 7. Demo plans and subscriptions so the console and gateway have data.
INSERT INTO plans(code,name,billing_mode,tier,status) VALUES
    ('coding-plan-basic','Coding Plan 基础版','coding_plan','basic','active'),
    ('token-plan-standard','Token Plan 标准版','token_plan','standard','active')
ON CONFLICT (code) DO NOTHING;

INSERT INTO org_coding_plan_subscriptions(org_id,plan_id,external_id,tier,seat_count,
    five_hour_credits_micro,weekly_credits_micro,monthly_credits_micro,status,expires_at)
SELECT o.id,(SELECT id FROM plans WHERE code='coding-plan-basic'),'biz-coding-'||o.code,'basic',5,
       10000000000,500000000000,2000000000000,'active',now()+interval '365 days'
FROM organizations o WHERE o.code IN ('yifang-tech','nova-labs')
ON CONFLICT (org_id,external_id) DO NOTHING;

INSERT INTO org_token_plan_subscriptions(org_id,plan_id,external_id,tier,seat_count,
    monthly_credits_micro,period_key,status,expires_at)
SELECT o.id,(SELECT id FROM plans WHERE code='token-plan-standard'),'biz-token-'||o.code,'standard',10,
       5000000000000,to_char(now(),'YYYY-MM'),'active',now()+interval '365 days'
FROM organizations o WHERE o.code IN ('qiming-network','xingtu-tech')
ON CONFLICT (org_id,external_id) DO NOTHING;
