CREATE TABLE org_customers (
    id BIGSERIAL PRIMARY KEY,
    owner_user_id BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    health_score INTEGER NOT NULL DEFAULT 100 CHECK (health_score BETWEEN 0 AND 100),
    risk_level TEXT NOT NULL DEFAULT 'low',
    remaining_credits BIGINT NOT NULL DEFAULT 0,
    contract_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT org_customer_status_check CHECK (status IN ('active','onboarding','suspended')),
    CONSTRAINT org_customer_risk_check CHECK (risk_level IN ('low','medium','high'))
);

CREATE TABLE price_versions (
    id BIGSERIAL PRIMARY KEY,
    model TEXT NOT NULL REFERENCES models(name) ON DELETE CASCADE,
    input_credits_per_1k BIGINT NOT NULL CHECK (input_credits_per_1k >= 0),
    output_credits_per_1k BIGINT NOT NULL CHECK (output_credits_per_1k >= 0),
    status TEXT NOT NULL DEFAULT 'draft',
    reason TEXT NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT price_version_status_check CHECK (status IN ('draft','approved','rejected','published'))
);

CREATE TABLE model_channels (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    base_url TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    weight INTEGER NOT NULL DEFAULT 100 CHECK (weight BETWEEN 0 AND 100),
    p95_latency_ms INTEGER NOT NULL DEFAULT 0,
    error_rate NUMERIC(8,6) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT model_channel_status_check CHECK (status IN ('active','disabled'))
);

CREATE TABLE routing_rules (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    model TEXT NOT NULL REFERENCES models(name) ON DELETE CASCADE,
    channel_id BIGINT NOT NULL REFERENCES model_channels(id) ON DELETE CASCADE,
    org_scope TEXT NOT NULL DEFAULT '*',
    region_scope TEXT NOT NULL DEFAULT '*',
    key_scope TEXT NOT NULL DEFAULT '*',
    traffic_percent INTEGER NOT NULL DEFAULT 100 CHECK (traffic_percent BETWEEN 0 AND 100),
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE config_versions (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    payload JSONB NOT NULL,
    snapshot JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft',
    effective_at TIMESTAMPTZ,
    released_at TIMESTAMPTZ,
    created_by BIGINT NOT NULL REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT config_version_status_check CHECK (status IN ('draft','approved','released','rolled_back'))
);

CREATE TABLE reconciliation_runs (
    id BIGSERIAL PRIMARY KEY,
    period_start TIMESTAMPTZ NOT NULL,
    period_end TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL DEFAULT 'completed',
    total_records INTEGER NOT NULL DEFAULT 0,
    difference_count INTEGER NOT NULL DEFAULT 0,
    run_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_run_status_check CHECK (status IN ('running','completed','failed')),
    CONSTRAINT reconciliation_period_check CHECK (period_start < period_end)
);

CREATE TABLE reconciliation_differences (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES reconciliation_runs(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_id TEXT,
    difference_type TEXT NOT NULL,
    amount BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'open',
    resolved_at TIMESTAMPTZ,
    resolved_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_difference_type_check CHECK (difference_type IN ('missing_usage','duplicate_usage','missing_billing','duplicate_billing','frozen_leak','amount_mismatch')),
    CONSTRAINT reconciliation_difference_status_check CHECK (status IN ('open','auto_fixed','manual_confirmed','reversed'))
);

CREATE TABLE risk_controls (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES org_customers(id) ON DELETE CASCADE,
    rule_name TEXT NOT NULL,
    action TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    reason TEXT NOT NULL DEFAULT '',
    actor_user_id BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT risk_action_check CHECK (action IN ('restrict','pause','release')),
    CONSTRAINT risk_status_check CHECK (status IN ('active','removed')),
    CONSTRAINT risk_customer_rule_unique UNIQUE (customer_id, rule_name)
);

CREATE TABLE reconciliation_approvals (
    id BIGSERIAL PRIMARY KEY,
    difference_id BIGINT NOT NULL UNIQUE REFERENCES reconciliation_differences(id) ON DELETE CASCADE,
    approved_by BIGINT NOT NULL REFERENCES users(id),
    reason TEXT NOT NULL DEFAULT '',
    approved_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO org_customers(owner_user_id,name,status,health_score,risk_level,remaining_credits,contract_synced_at)
SELECT u.id, u.display_name || '（' || u.email || '）', 'active',
       CASE WHEN COALESCE(b.cash_credits+b.grant_credits-b.frozen_credits,0) < 100000 THEN 70 ELSE 95 END,
       CASE WHEN COALESCE(b.cash_credits+b.grant_credits-b.frozen_credits,0) < 100000 THEN 'medium' ELSE 'low' END,
       COALESCE(b.cash_credits+b.grant_credits-b.frozen_credits,0), now()
FROM users u LEFT JOIN balances b ON b.user_id=u.id;

INSERT INTO model_channels(name,base_url,status,weight,p95_latency_ms,error_rate)
VALUES ('default-openai-compatible','https://api.openai.com/v1','active',100,850,0.001);

INSERT INTO routing_rules(name,model,channel_id,org_scope,region_scope,key_scope,traffic_percent)
SELECT 'default-'||m.name,m.name,c.id,'*','*','*',100 FROM models m CROSS JOIN model_channels c WHERE c.name='default-openai-compatible';

CREATE INDEX org_customers_risk_idx ON org_customers(risk_level, health_score);
CREATE INDEX price_versions_model_idx ON price_versions(model, status, created_at DESC);
CREATE INDEX routing_rules_model_idx ON routing_rules(model, enabled);
CREATE INDEX config_versions_status_idx ON config_versions(status, created_at DESC);
CREATE INDEX reconciliation_differences_run_idx ON reconciliation_differences(run_id, status);
CREATE INDEX risk_controls_customer_idx ON risk_controls(customer_id, status);
