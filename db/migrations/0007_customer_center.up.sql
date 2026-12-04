CREATE TABLE model_prices (
    model TEXT PRIMARY KEY REFERENCES models(name) ON DELETE CASCADE,
    input_credits_per_1k BIGINT NOT NULL CHECK (input_credits_per_1k >= 0),
    output_credits_per_1k BIGINT NOT NULL CHECK (output_credits_per_1k >= 0),
    status TEXT NOT NULL DEFAULT 'active',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT model_prices_status_check CHECK (status IN ('active','disabled'))
);

INSERT INTO model_prices(model,input_credits_per_1k,output_credits_per_1k)
SELECT name,150,600 FROM models WHERE name='gpt-4o-mini';
INSERT INTO model_prices(model,input_credits_per_1k,output_credits_per_1k)
SELECT name,2500,10000 FROM models WHERE name='gpt-4o';

CREATE TABLE billing_orders (
    id BIGSERIAL PRIMARY KEY,
    order_no TEXT NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount BIGINT NOT NULL CHECK (amount >= 0),
    status TEXT NOT NULL DEFAULT 'paid',
    external_id TEXT,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT billing_order_status_check CHECK (status IN ('pending','paid','failed','refunded'))
);

CREATE TABLE recharges (
    id BIGSERIAL PRIMARY KEY,
    order_no TEXT NOT NULL REFERENCES billing_orders(order_no) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount BIGINT NOT NULL CHECK (amount >= 0),
    status TEXT NOT NULL DEFAULT 'synced',
    sync_status TEXT NOT NULL DEFAULT 'success',
    external_id TEXT,
    synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT recharge_status_check CHECK (status IN ('pending','synced','failed')),
    CONSTRAINT recharge_sync_status_check CHECK (sync_status IN ('pending','success','failed'))
);

CREATE INDEX billing_orders_user_idx ON billing_orders(user_id, created_at DESC);
CREATE INDEX recharges_user_idx ON recharges(user_id, created_at DESC);

INSERT INTO billing_orders(order_no,user_id,amount,status,external_id,paid_at)
SELECT 'ORD-'||id||'-F09',id,1000000,'paid','EXT-'||id,now() FROM users;
INSERT INTO recharges(order_no,user_id,amount,status,sync_status,external_id,synced_at)
SELECT o.order_no,o.user_id,o.amount,'synced','success',o.external_id,o.paid_at FROM billing_orders o;

CREATE TABLE alert_rules (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    metric TEXT NOT NULL,
    operator TEXT NOT NULL,
    threshold NUMERIC(18,2) NOT NULL,
    duration_minutes INTEGER NOT NULL DEFAULT 5 CHECK (duration_minutes >= 1),
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT alert_metric_check CHECK (metric IN ('credit_usage','error_rate','latency','rate_limit')),
    CONSTRAINT alert_operator_check CHECK (operator IN ('gt','lt')),
    CONSTRAINT alert_rules_user_name_unique UNIQUE (user_id, name)
);

CREATE TABLE alert_events (
    id BIGSERIAL PRIMARY KEY,
    rule_id BIGINT NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    metric TEXT NOT NULL,
    value NUMERIC(18,2) NOT NULL,
    status TEXT NOT NULL DEFAULT 'triggered',
    triggered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT alert_event_status_check CHECK (status IN ('triggered','resolved'))
);

CREATE TABLE notifications (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE org_settings (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    mfa_required BOOLEAN NOT NULL DEFAULT false,
    ip_whitelist TEXT NOT NULL DEFAULT '',
    session_minutes INTEGER NOT NULL DEFAULT 1440 CHECK (session_minutes BETWEEN 5 AND 10080),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO org_settings(user_id) SELECT id FROM users;

CREATE INDEX alert_rules_user_idx ON alert_rules(user_id, enabled);
CREATE INDEX alert_events_user_idx ON alert_events(user_id, triggered_at DESC);
CREATE INDEX notifications_user_idx ON notifications(user_id, created_at DESC);
