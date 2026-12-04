CREATE TABLE plans (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    price_credits BIGINT NOT NULL DEFAULT 0 CHECK (price_credits >= 0),
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT plans_status_check CHECK (status IN ('active','disabled')),
    CONSTRAINT plans_overflow_check CHECK (overflow_policy IN ('reject','pay_as_you_go'))
);

CREATE TABLE plan_entitlements (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    period_type TEXT NOT NULL,
    credits BIGINT NOT NULL CHECK (credits >= 0),
    CONSTRAINT plan_entitlements_unique UNIQUE (plan_id, period_type),
    CONSTRAINT plan_period_check CHECK (period_type IN ('five_hour','weekly','monthly'))
);

CREATE TABLE user_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id BIGINT NOT NULL REFERENCES plans(id),
    status TEXT NOT NULL DEFAULT 'active',
    starts_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT subscription_status_check CHECK (status IN ('active','expired','canceled'))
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
    CONSTRAINT entitlement_period_unique UNIQUE (user_id, period_type, period_start),
    CONSTRAINT entitlement_period_check CHECK (period_type IN ('five_hour','weekly','monthly'))
);

CREATE TABLE booster_packs (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    total_credits BIGINT NOT NULL CHECK (total_credits > 0),
    remaining_credits BIGINT NOT NULL CHECK (remaining_credits >= 0),
    status TEXT NOT NULL DEFAULT 'active',
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT booster_status_check CHECK (status IN ('active','used','expired')),
    CONSTRAINT booster_remaining_check CHECK (remaining_credits <= total_credits)
);

CREATE TABLE seats (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES plans(id),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    seat_key TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active',
    bound_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    unbound_at TIMESTAMPTZ,
    CONSTRAINT seat_status_check CHECK (status IN ('active','disabled','unbound'))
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
    CONSTRAINT seat_quota_period_unique UNIQUE (seat_id, period_type, period_start),
    CONSTRAINT seat_quota_period_check CHECK (period_type IN ('five_hour','weekly','monthly'))
);

CREATE INDEX entitlement_active_idx ON entitlement_balances(user_id, period_type, reset_at DESC);
CREATE INDEX booster_active_idx ON booster_packs(user_id, status, expires_at);
CREATE INDEX seat_user_idx ON seats(user_id, status);

INSERT INTO plans(code,name,price_credits,overflow_policy) VALUES
    ('team_pro','Team Pro',1000000,'pay_as_you_go'),
    ('team_starter','Team Starter',100000,'reject');
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'five_hour',100000 FROM plans WHERE code='team_pro';
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'weekly',500000 FROM plans WHERE code='team_pro';
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'monthly',2000000 FROM plans WHERE code='team_pro';
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'five_hour',20000 FROM plans WHERE code='team_starter';
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'weekly',100000 FROM plans WHERE code='team_starter';
INSERT INTO plan_entitlements(plan_id,period_type,credits)
SELECT id,'monthly',300000 FROM plans WHERE code='team_starter';
INSERT INTO user_subscriptions(user_id,plan_id,expires_at)
SELECT id,(SELECT id FROM plans WHERE code='team_pro'),now() + interval '30 days' FROM users;
INSERT INTO seats(plan_id,user_id,seat_key)
SELECT (SELECT id FROM plans WHERE code='team_pro'),id,'seat-'||id FROM users;
