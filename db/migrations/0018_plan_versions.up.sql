-- M3: organization-grade plan templates with immutable published versions.
ALTER TABLE plans
    ADD COLUMN billing_mode TEXT NOT NULL DEFAULT 'hybrid',
    ADD COLUMN description TEXT NOT NULL DEFAULT '',
    ADD COLUMN current_version_no BIGINT NOT NULL DEFAULT 1;
ALTER TABLE plans
    ADD CONSTRAINT plans_billing_mode_check CHECK (billing_mode IN ('balance','period','seat','hybrid'));

CREATE TABLE plan_versions (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    version_no BIGINT NOT NULL,
    billing_mode TEXT NOT NULL,
    period_type TEXT NOT NULL DEFAULT 'monthly',
    validity_days INTEGER,
    base_credits BIGINT NOT NULL DEFAULT 0,
    balance_credits BIGINT NOT NULL DEFAULT 0,
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    rate_limit_tps INTEGER NOT NULL DEFAULT 0,
    rate_limit_rpm INTEGER NOT NULL DEFAULT 0,
    rate_limit_tpm BIGINT NOT NULL DEFAULT 0,
    concurrency_limit INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'draft',
    created_by BIGINT REFERENCES internal_users(id),
    approved_by BIGINT REFERENCES internal_users(id),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (plan_id, version_no),
    CONSTRAINT plan_version_billing_check CHECK (billing_mode IN ('balance','period','seat','hybrid')),
    CONSTRAINT plan_version_period_check CHECK (period_type IN ('monthly','quarterly','yearly','custom')),
    CONSTRAINT plan_version_overflow_check CHECK (overflow_policy IN ('reject','downgrade','organizational_pool','booster')),
    CONSTRAINT plan_version_limits_check CHECK (rate_limit_tps>=0 AND rate_limit_rpm>=0 AND rate_limit_tpm>=0 AND concurrency_limit>=0),
    CONSTRAINT plan_version_status_check CHECK (status IN ('draft','approved','active','retired'))
);

CREATE TABLE plan_version_models (
    plan_version_id BIGINT NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    PRIMARY KEY (plan_version_id, model)
);

CREATE TABLE plan_version_seat_templates (
    plan_version_id BIGINT NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
    seat_type TEXT NOT NULL,
    scene_ratio_selector TEXT NOT NULL DEFAULT 'default',
    five_hour_credits BIGINT NOT NULL DEFAULT 0,
    weekly_credits BIGINT NOT NULL DEFAULT 0,
    monthly_credits BIGINT NOT NULL DEFAULT 0,
    rate_limit_tps INTEGER NOT NULL DEFAULT 0,
    rate_limit_rpm INTEGER NOT NULL DEFAULT 0,
    rate_limit_tpm BIGINT NOT NULL DEFAULT 0,
    concurrency_limit INTEGER NOT NULL DEFAULT 0,
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    PRIMARY KEY (plan_version_id, seat_type),
    CONSTRAINT plan_seat_type_check CHECK (seat_type IN ('api','coding_plan')),
    CONSTRAINT plan_seat_overflow_check CHECK (overflow_policy IN ('reject','downgrade','organizational_pool','booster'))
);

ALTER TABLE contracts
    ADD COLUMN plan_id BIGINT REFERENCES plans(id),
    ADD COLUMN plan_version_id BIGINT REFERENCES plan_versions(id);

-- Backfill: existing plans receive an immutable active v1 from old user-grade entitlements.
INSERT INTO plan_versions(plan_id,version_no,billing_mode,period_type,base_credits,overflow_policy,status,reason)
SELECT p.id,1,p.billing_mode,'monthly',COALESCE((SELECT pe.credits FROM plan_entitlements pe WHERE pe.plan_id=p.id AND pe.period_type='monthly'),p.price_credits),
       CASE p.overflow_policy WHEN 'pay_as_you_go' THEN 'organizational_pool' ELSE p.overflow_policy END,
       'active','backfill from legacy plan entitlements'
FROM plans p;
UPDATE plans SET current_version_no=1;

