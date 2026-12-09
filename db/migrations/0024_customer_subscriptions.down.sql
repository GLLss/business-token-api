-- Roll back to contract-based commercial storage.
DELETE FROM org_token_plan_subscriptions WHERE external_id LIKE 'biz-token-%';
DELETE FROM org_coding_plan_subscriptions WHERE external_id LIKE 'biz-coding-%';
DELETE FROM plans WHERE code IN ('coding-plan-basic','token-plan-standard');

DROP TABLE IF EXISTS org_token_plan_subscriptions;
DROP TABLE IF EXISTS org_coding_plan_subscriptions;

ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS api_keys_plan_scope_check;
ALTER TABLE api_keys DROP CONSTRAINT IF EXISTS api_keys_type_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_type_check CHECK (key_type IN ('standard','coding_plan'));

CREATE TABLE contracts (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    contract_no TEXT NOT NULL UNIQUE,
    billing_mode TEXT NOT NULL DEFAULT 'hybrid',
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT contracts_status_check CHECK (status IN ('draft','active','suspended','terminated','expired')),
    CONSTRAINT contracts_mode_check CHECK (billing_mode IN ('balance','period','seat','hybrid'))
);

ALTER TABLE quota_accounts ADD COLUMN contract_id BIGINT REFERENCES contracts(id);

ALTER TABLE entitlement_sync_events ADD COLUMN contract_id BIGINT REFERENCES contracts(id);
ALTER TABLE entitlement_sync_events DROP CONSTRAINT IF EXISTS entitlement_event_type_check;
ALTER TABLE entitlement_sync_events ADD CONSTRAINT contract_event_type_check
    CHECK (event_type IN ('balance_issue','package_issue','package_reset','seat_issue',
                          'entitlement_expire','status_change','usage_report'));
ALTER TABLE entitlement_sync_events RENAME TO contract_sync_events;
