-- Dedicated-line gateway: organizations, contracts, canonical billing and runtime controls.
CREATE TABLE organizations (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    status TEXT NOT NULL DEFAULT 'active',
    risk_level TEXT NOT NULL DEFAULT 'low',
    health_score INTEGER NOT NULL DEFAULT 100 CHECK (health_score BETWEEN 0 AND 100),
    rate_limit_per_second INTEGER NOT NULL DEFAULT 100,
    rate_limit_per_minute INTEGER NOT NULL DEFAULT 3000,
    rate_limit_tpm BIGINT NOT NULL DEFAULT 1000000,
    concurrency_limit INTEGER NOT NULL DEFAULT 200,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT organizations_status_check CHECK (status IN ('active','suspended','terminated'))
);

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

CREATE TABLE org_users (
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'member',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, user_id),
    CONSTRAINT org_users_role_check CHECK (role IN ('admin','member'))
);
CREATE UNIQUE INDEX org_users_user_org_idx ON org_users(user_id, org_id);
CREATE UNIQUE INDEX org_users_single_admin_idx ON org_users(org_id) WHERE role='admin';

CREATE TABLE org_access_rules (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    access_region TEXT NOT NULL DEFAULT '*',
    access_endpoint TEXT NOT NULL DEFAULT '*',
    allowed_cidrs TEXT[] NOT NULL DEFAULT '{0.0.0.0/0,::/0}',
    dns_policy TEXT NOT NULL DEFAULT 'direct',
    failover_region TEXT NOT NULL DEFAULT '*',
    latency_policy TEXT NOT NULL DEFAULT 'latency',
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX org_access_rules_org_idx ON org_access_rules(org_id, enabled);

-- Development fixtures: organizations are B2B customers reached over dedicated lines.
INSERT INTO organizations(code,name,timezone,status,risk_level,health_score) VALUES
    ('yifang-tech','上海翼方科技有限公司','Asia/Shanghai','active','low',96),
    ('qiming-network','深圳启明网络科技有限公司','Asia/Shanghai','active','medium',78),
    ('nova-labs','Nova Labs','UTC','active','low',84),
    ('xingtu-tech','武汉星图科技有限公司','Asia/Shanghai','active','high',52);

INSERT INTO contracts(org_id,contract_no,billing_mode,status,effective_at,expires_at)
SELECT id,code||'-CONTRACT',CASE code WHEN 'nova-labs' THEN 'balance' ELSE 'hybrid' END,'active',
       now()-interval '30 days',now()+interval '365 days'
FROM organizations;

INSERT INTO org_access_rules(org_id,access_region,allowed_cidrs,dns_policy,failover_region)
SELECT id,CASE code WHEN 'nova-labs' THEN 'global' ELSE 'cn-east' END,
       '{0.0.0.0/0,::/0}','direct','cn-east'
FROM organizations;

INSERT INTO org_users(org_id,user_id,role)
SELECT o.id,u.id,CASE WHEN u.email IN ('yf@demo.test','qiming@demo.test','nova@demo.test','xingtu@demo.test') THEN 'admin' ELSE 'member' END
FROM organizations o
JOIN users u ON u.email IN (
    'yf@demo.test','shulan@demo.test','qiming@demo.test','lingxi@demo.test',
    'nova@demo.test','yuanshan@demo.test','fangzhou@demo.test','xingtu@demo.test'
)
WHERE (o.code='yifang-tech' AND u.email IN ('yf@demo.test','shulan@demo.test'))
   OR (o.code='qiming-network' AND u.email IN ('qiming@demo.test','lingxi@demo.test'))
   OR (o.code='nova-labs' AND u.email IN ('nova@demo.test','yuanshan@demo.test'))
   OR (o.code='xingtu-tech' AND u.email IN ('xingtu@demo.test','fangzhou@demo.test'));

CREATE TABLE org_settings (
    org_id BIGINT PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    mfa_required BOOLEAN NOT NULL DEFAULT false,
    ip_whitelist TEXT NOT NULL DEFAULT '',
    session_minutes INTEGER NOT NULL DEFAULT 1440 CHECK (session_minutes BETWEEN 5 AND 10080),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO org_settings(org_id) SELECT id FROM organizations;

CREATE TABLE risk_controls (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    rule_name TEXT NOT NULL,
    action TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    reason TEXT NOT NULL DEFAULT '',
    actor_user_id BIGINT NOT NULL REFERENCES internal_users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT risk_action_check CHECK (action IN ('restrict','pause','release')),
    CONSTRAINT risk_status_check CHECK (status IN ('active','removed')),
    CONSTRAINT risk_org_rule_unique UNIQUE (org_id, rule_name)
);
CREATE INDEX risk_controls_org_idx ON risk_controls(org_id, status);

INSERT INTO risk_controls(org_id,rule_name,action,status,reason,actor_user_id)
SELECT id,'usage_spike_review','restrict','active','近 1 小时请求量突增，等待运营复核',
       (SELECT id FROM internal_users WHERE email='ops@demo.test')
FROM organizations WHERE code='xingtu-tech';

ALTER TABLE users
    ADD COLUMN rate_limit_per_second INTEGER NOT NULL DEFAULT 20,
    ADD COLUMN rate_limit_per_minute INTEGER NOT NULL DEFAULT 120,
    ADD COLUMN rate_limit_tpm BIGINT NOT NULL DEFAULT 200000,
    ADD COLUMN concurrency_limit INTEGER NOT NULL DEFAULT 20;

ALTER TABLE api_keys
    ADD COLUMN org_id BIGINT REFERENCES organizations(id),
    ADD COLUMN seat_id BIGINT,
    ADD COLUMN project_id TEXT,
    ADD COLUMN rate_limit_per_second INTEGER NOT NULL DEFAULT 10,
    ADD COLUMN rate_limit_tpm BIGINT NOT NULL DEFAULT 200000,
    ADD COLUMN concurrency_limit INTEGER NOT NULL DEFAULT 20,
    ADD COLUMN quota_micro_credits BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN idempotency_key TEXT;
ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_organization_member_fk
    FOREIGN KEY (user_id, org_id) REFERENCES org_users(user_id, org_id);
ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_organization_scope_check
    CHECK ((org_id IS NULL AND seat_id IS NULL) OR org_id IS NOT NULL);
CREATE INDEX api_keys_user_idx ON api_keys(user_id, status);
CREATE INDEX api_keys_org_idx ON api_keys(org_id) WHERE org_id IS NOT NULL;
CREATE INDEX api_keys_seat_idx ON api_keys(seat_id) WHERE seat_id IS NOT NULL;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_idempotency_unique UNIQUE (idempotency_key);

ALTER TABLE seats
    ADD COLUMN org_id BIGINT REFERENCES organizations(id),
    ADD COLUMN seat_type TEXT NOT NULL DEFAULT 'api',
    ADD COLUMN project_id TEXT,
    ADD COLUMN rate_limit_per_second INTEGER NOT NULL DEFAULT 20,
    ADD COLUMN rate_limit_per_minute INTEGER NOT NULL DEFAULT 300,
    ADD COLUMN rate_limit_tpm BIGINT NOT NULL DEFAULT 400000,
    ADD COLUMN concurrency_limit INTEGER NOT NULL DEFAULT 50,
    ADD COLUMN effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN expires_at TIMESTAMPTZ;
ALTER TABLE seats ALTER COLUMN org_id SET NOT NULL;
ALTER TABLE seats
    ADD CONSTRAINT seats_organization_user_fk
    FOREIGN KEY (org_id, user_id) REFERENCES org_users(org_id, user_id);
ALTER TABLE seats DROP CONSTRAINT IF EXISTS seats_type_check;
ALTER TABLE seats ADD CONSTRAINT seats_type_check CHECK (seat_type IN ('api','coding_plan'));
CREATE UNIQUE INDEX seats_id_org_idx ON seats(id, org_id);
ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_seat_scope_fk
    FOREIGN KEY (seat_id, org_id) REFERENCES seats(id, org_id);

CREATE TABLE seat_bindings (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    seat_id BIGINT NOT NULL REFERENCES seats(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    binding_type TEXT NOT NULL DEFAULT 'user',
    external_subject TEXT,
    status TEXT NOT NULL DEFAULT 'active',
    bound_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    unbound_at TIMESTAMPTZ,
    CONSTRAINT seat_bindings_type_check CHECK (binding_type IN ('user','email','sso','employee','service')),
    CONSTRAINT seat_bindings_status_check CHECK (status IN ('active','unbound')),
    CONSTRAINT seat_bindings_unique UNIQUE (seat_id, user_id, binding_type)
);
ALTER TABLE seat_bindings
    ADD CONSTRAINT seat_bindings_organization_user_fk
    FOREIGN KEY (org_id, user_id) REFERENCES org_users(org_id, user_id),
    ADD CONSTRAINT seat_bindings_seat_scope_fk
    FOREIGN KEY (seat_id, org_id) REFERENCES seats(id, org_id);

ALTER TABLE request_logs
    ADD COLUMN org_id BIGINT REFERENCES organizations(id),
    ADD COLUMN seat_id BIGINT,
    ADD COLUMN project_id TEXT,
    ADD COLUMN upstream_model TEXT,
    ADD COLUMN cached_tokens INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN tool_tokens INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN input_micro_credits BIGINT,
    ADD COLUMN output_micro_credits BIGINT,
    ADD COLUMN base_micro_credits BIGINT,
    ADD COLUMN final_micro_credits BIGINT,
    ADD COLUMN price_version TEXT,
    ADD COLUMN ratio_version TEXT,
    ADD COLUMN route_snapshot JSONB,
    ADD COLUMN price_snapshot JSONB,
    ADD COLUMN ratio_snapshot JSONB,
    ADD COLUMN billing_status TEXT NOT NULL DEFAULT 'not_applicable',
    ADD COLUMN idempotency_key TEXT;
ALTER TABLE request_logs ADD CONSTRAINT request_logs_billing_status_check
    CHECK (billing_status IN ('not_applicable','pending','committed','failed','released','uncertain','reversed'));
UPDATE request_logs l
SET org_id=m.org_id
FROM org_users m
WHERE m.user_id=l.user_id;
CREATE INDEX request_logs_org_created_idx ON request_logs(org_id, created_at DESC);

ALTER TABLE models
    ADD COLUMN upstream_model TEXT,
    ADD COLUMN context_window INTEGER,
    ADD COLUMN supports_stream BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN supports_tools BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN supports_multimodal BOOLEAN NOT NULL DEFAULT false;
UPDATE models SET upstream_model=name WHERE upstream_model IS NULL;

ALTER TABLE model_prices
    ADD COLUMN input_micro_credits_per_million BIGINT,
    ADD COLUMN output_micro_credits_per_million BIGINT,
    ADD COLUMN cache_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN tool_micro_credits_per_million BIGINT NOT NULL DEFAULT 0;
UPDATE model_prices SET
    input_micro_credits_per_million=input_credits_per_1k*1000000000,
    output_micro_credits_per_million=output_credits_per_1k*1000000000;
ALTER TABLE model_prices ALTER COLUMN input_micro_credits_per_million SET NOT NULL;
ALTER TABLE model_prices ALTER COLUMN output_micro_credits_per_million SET NOT NULL;

ALTER TABLE price_versions
    ADD COLUMN input_micro_credits_per_million BIGINT,
    ADD COLUMN output_micro_credits_per_million BIGINT,
    ADD COLUMN cache_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN tool_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN ratio_version TEXT;
UPDATE price_versions SET
    input_micro_credits_per_million=input_credits_per_1k*1000000000,
    output_micro_credits_per_million=output_credits_per_1k*1000000000;
ALTER TABLE price_versions ALTER COLUMN input_micro_credits_per_million SET NOT NULL;
ALTER TABLE price_versions ALTER COLUMN output_micro_credits_per_million SET NOT NULL;

CREATE TABLE ratio_versions (
    id BIGSERIAL PRIMARY KEY,
    version TEXT NOT NULL,
    scope_type TEXT NOT NULL,
    selector TEXT NOT NULL DEFAULT '*',
    org_id BIGINT REFERENCES organizations(id),
    ratio_micro BIGINT NOT NULL DEFAULT 1000000 CHECK (ratio_micro > 0),
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES internal_users(id),
    approved_by BIGINT REFERENCES internal_users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ratio_scope_check CHECK (scope_type IN ('global','model','org','plan','seat','scene','ability')),
    CONSTRAINT ratio_status_check CHECK (status IN ('draft','approved','active','disabled','rolled_back'))
);
INSERT INTO ratio_versions(version,scope_type,selector,status,created_by)
SELECT 'ratio-v1','global','*','active',NULL;
CREATE UNIQUE INDEX ratio_versions_active_unique ON ratio_versions(version,scope_type,selector,COALESCE(org_id,0))
    WHERE status IN ('draft','approved','active');

ALTER TABLE model_channels
    ADD COLUMN api_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN upstream_model_prefix TEXT NOT NULL DEFAULT '',
    ADD COLUMN priority INTEGER NOT NULL DEFAULT 100,
    ADD COLUMN cost_factor_micro BIGINT NOT NULL DEFAULT 1000000,
    ADD COLUMN region TEXT NOT NULL DEFAULT 'global',
    ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT true;
UPDATE model_channels SET enabled=(status='active');

ALTER TABLE routing_rules
    ADD COLUMN upstream_model TEXT,
    ADD COLUMN fallback_channel_id BIGINT,
    ADD COLUMN gray_percent INTEGER NOT NULL DEFAULT 100 CHECK (gray_percent BETWEEN 0 AND 100),
    ADD COLUMN compliance_region TEXT NOT NULL DEFAULT '*';
UPDATE routing_rules SET upstream_model=model WHERE upstream_model IS NULL;

CREATE TABLE quota_accounts (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    contract_id BIGINT REFERENCES contracts(id),
    owner_type TEXT NOT NULL,
    owner_id BIGINT NOT NULL,
    source_type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    period_type TEXT NOT NULL DEFAULT 'one_time',
    period_key TEXT NOT NULL DEFAULT 'one_time',
    period_start TIMESTAMPTZ,
    reset_at TIMESTAMPTZ,
    total_micro_credits BIGINT NOT NULL CHECK (total_micro_credits >= 0),
    remaining_micro_credits BIGINT NOT NULL CHECK (remaining_micro_credits >= 0),
    frozen_micro_credits BIGINT NOT NULL DEFAULT 0 CHECK (frozen_micro_credits >= 0),
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    priority INTEGER NOT NULL DEFAULT 100,
    status TEXT NOT NULL DEFAULT 'active',
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expire_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT quota_owner_check CHECK (owner_type IN ('user','org','seat')),
    CONSTRAINT quota_source_check CHECK (source_type IN ('balance','period_package','booster','seat_quota')),
    CONSTRAINT quota_period_check CHECK (period_type IN ('one_time','five_hour','weekly','monthly','quarterly','yearly','custom')),
    CONSTRAINT quota_overflow_check CHECK (overflow_policy IN ('reject','downgrade','organizational_pool','booster')),
    CONSTRAINT quota_status_check CHECK (status IN ('active','disabled','expired','reset_pending')),
    
    CONSTRAINT quota_owner_scope_check CHECK (
        (owner_type='user' AND org_id IS NULL) OR
        (owner_type='org' AND org_id IS NOT NULL) OR
        (owner_type='seat' AND org_id IS NOT NULL)
    )
);
CREATE UNIQUE INDEX quota_accounts_unique ON quota_accounts(
    COALESCE(org_id,0),owner_type,owner_id,source_type,source_id,period_key
);
CREATE INDEX quota_accounts_lookup_idx ON quota_accounts(owner_type,owner_id,status,priority,reset_at NULLS LAST);
CREATE INDEX quota_accounts_org_lookup_idx ON quota_accounts(org_id,owner_type,owner_id,status,priority);

INSERT INTO quota_accounts(org_id,contract_id,owner_type,owner_id,source_type,source_id,total_micro_credits,remaining_micro_credits,priority)
SELECT c.org_id,c.id,'org',c.org_id,'balance','balance:org:'||c.org_id,
       5000000000,5000000000,10
FROM contracts c WHERE c.status='active';
INSERT INTO quota_accounts(owner_type,owner_id,source_type,source_id,total_micro_credits,remaining_micro_credits,priority)
SELECT 'user',b.user_id,'balance','balance:user:'||b.user_id,
       (b.cash_credits+b.grant_credits)*1000000,
       GREATEST(b.cash_credits+b.grant_credits-b.frozen_credits,0)*1000000,
       10
FROM balances b;
CREATE INDEX quota_accounts_expiry_idx ON quota_accounts(expire_at) WHERE status='active';

CREATE TABLE quota_frozen_records (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    idempotency_key TEXT,
    owner_type TEXT NOT NULL,
    owner_id BIGINT NOT NULL,
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    seat_id BIGINT,
    api_key_id BIGINT,
    estimated_micro_credits BIGINT NOT NULL CHECK (estimated_micro_credits >= 0),
    actual_micro_credits BIGINT,
    allocations JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'held',
    expires_at TIMESTAMPTZ NOT NULL,
    released_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT frozen_owner_check CHECK (owner_type IN ('user','org','seat')),
    CONSTRAINT frozen_owner_scope_check CHECK (
        (owner_type='user' AND org_id IS NULL) OR
        (owner_type='org' AND org_id IS NOT NULL) OR
        (owner_type='seat' AND org_id IS NOT NULL)
    ),
    CONSTRAINT frozen_status_check CHECK (status IN ('held','committed','released','expired','compensating')),
    CONSTRAINT quota_frozen_request_unique UNIQUE (request_id)
);
CREATE INDEX quota_frozen_expiry_idx ON quota_frozen_records(expires_at) WHERE status='held';
CREATE INDEX quota_frozen_owner_idx ON quota_frozen_records(owner_type,owner_id,created_at DESC);
CREATE INDEX quota_frozen_org_idx ON quota_frozen_records(org_id,created_at DESC) WHERE org_id IS NOT NULL;

CREATE TABLE usage_requests (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    idempotency_key TEXT,
    trace_id TEXT NOT NULL,
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    seat_id BIGINT,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    project_id TEXT,
    model_id BIGINT NOT NULL REFERENCES models(id),
    model TEXT NOT NULL,
    upstream_model TEXT NOT NULL,
    route_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL,
    upstream_status INTEGER,
    error_code TEXT,
    error TEXT,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    cached_tokens BIGINT NOT NULL DEFAULT 0,
    tool_tokens BIGINT NOT NULL DEFAULT 0,
    total_tokens BIGINT NOT NULL DEFAULT 0,
    base_micro_credits BIGINT NOT NULL DEFAULT 0,
    final_micro_credits BIGINT NOT NULL DEFAULT 0,
    price_version TEXT,
    ratio_version TEXT,
    price_snapshot JSONB,
    ratio_snapshot JSONB,
    billing_status TEXT NOT NULL DEFAULT 'pending',
    latency_ms INTEGER NOT NULL DEFAULT 0,
    stream BOOLEAN NOT NULL DEFAULT false,
    first_token_latency_ms INTEGER,
    upstream_disconnected BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    settled_at TIMESTAMPTZ,
    CONSTRAINT usage_request_status_check CHECK (status IN ('success','error','canceled','partial_success','billing_uncertain')),
    CONSTRAINT usage_request_billing_check CHECK (billing_status IN ('not_applicable','pending','committed','failed','released','uncertain','reversed')),
    CONSTRAINT usage_requests_idempotency_unique UNIQUE (idempotency_key)
);
CREATE UNIQUE INDEX usage_requests_request_unique ON usage_requests(request_id);
CREATE INDEX usage_requests_org_time_idx ON usage_requests(org_id,created_at DESC);
CREATE INDEX usage_requests_pending_idx ON usage_requests(created_at,id) WHERE billing_status='pending';
CREATE INDEX usage_requests_uncertain_idx ON usage_requests(created_at,id) WHERE billing_status='uncertain';

CREATE TABLE billing_transactions (
    id BIGSERIAL PRIMARY KEY,
    idempotency_key TEXT NOT NULL,
    request_id TEXT NOT NULL,
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    seat_id BIGINT,
    api_key_id BIGINT,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    billing_type TEXT NOT NULL DEFAULT 'consume',
    estimated_micro_credits BIGINT NOT NULL DEFAULT 0,
    actual_micro_credits BIGINT NOT NULL DEFAULT 0,
    released_micro_credits BIGINT NOT NULL DEFAULT 0,
    quota_allocations JSONB NOT NULL DEFAULT '{}'::jsonb,
    price_version TEXT,
    ratio_version TEXT,
    price_snapshot JSONB,
    ratio_snapshot JSONB,
    route_snapshot JSONB,
    status TEXT NOT NULL DEFAULT 'pending',
    event_id TEXT,
    trace_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    committed_at TIMESTAMPTZ,
    CONSTRAINT billing_tx_type_check CHECK (billing_type IN ('consume','release','compensation','reversal')),
    CONSTRAINT billing_tx_status_check CHECK (status IN ('pending','committed','failed','reversed')),
    CONSTRAINT billing_tx_request_type_unique UNIQUE (request_id,billing_type)
);
CREATE UNIQUE INDEX billing_transactions_idempotency_unique ON billing_transactions(idempotency_key);
CREATE INDEX billing_transactions_org_created_idx ON billing_transactions(org_id,created_at DESC);
CREATE INDEX billing_transactions_pending_idx ON billing_transactions(created_at,id) WHERE status='pending';

CREATE TABLE outbox_events (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT NOT NULL UNIQUE,
    topic TEXT NOT NULL,
    event_key TEXT NOT NULL,
    event_type TEXT NOT NULL,
    aggregate_type TEXT NOT NULL DEFAULT 'request',
    aggregate_id TEXT NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT outbox_status_check CHECK (status IN ('pending','published','failed','dead_letter'))
);
CREATE INDEX outbox_events_unpublished_idx ON outbox_events(status,available_at,id) WHERE status='pending';

CREATE TABLE contract_sync_events (
    id BIGSERIAL PRIMARY KEY,
    event_id TEXT NOT NULL UNIQUE,
    event_type TEXT NOT NULL,
    org_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    contract_id BIGINT REFERENCES contracts(id),
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'received',
    error TEXT,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    CONSTRAINT contract_event_type_check CHECK (event_type IN ('balance_issue','package_issue','package_reset','seat_issue','entitlement_expire','status_change','usage_report')),
    CONSTRAINT contract_event_status_check CHECK (status IN ('received','processed','failed'))
);

CREATE TABLE runtime_config_snapshots (
    id BIGSERIAL PRIMARY KEY,
    version TEXT NOT NULL UNIQUE,
    payload JSONB NOT NULL,
    checksum TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    loaded_at TIMESTAMPTZ,
    CONSTRAINT runtime_config_status_check CHECK (status IN ('active','previous','disabled'))
);
