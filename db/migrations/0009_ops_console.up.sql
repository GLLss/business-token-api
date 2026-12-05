-- Internal operations staff and external customer users are seeded separately.
INSERT INTO internal_users(email,password_hash,display_name,role) VALUES
    ('super@demo.test','$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6','林墨','ops_super_admin'),
    ('ops@demo.test','$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6','周岚','ops_admin'),
    ('finance-ops@demo.test','$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6','陈一帆','ops_finance_admin')
ON CONFLICT (email) DO NOTHING;

WITH customer_seed(email,display_name) AS (
    VALUES
        ('yf@demo.test','上海云帆科技'),
        ('shulan@demo.test','杭州数澜智能'),
        ('qiming@demo.test','深圳启明网络'),
        ('lingxi@demo.test','广州灵犀数据'),
        ('nova@demo.test','Nova Labs'),
        ('yuanshan@demo.test','北京远山科技'),
        ('fangzhou@demo.test','成都方舟智能'),
        ('xingtu@demo.test','武汉星图科技')
)
INSERT INTO users(email,password_hash,display_name)
SELECT email,'$2a$10$dXVItIJ8FKp5sZG1aJfV8Ou2BL.Dl4lLjCrOlyOvpB6MhQ1Zbr.b6',display_name
FROM customer_seed
ON CONFLICT (email) DO NOTHING;

INSERT INTO balances(user_id,cash_credits,grant_credits)
SELECT id,1000000,200000
FROM users
WHERE email IN (
    'yf@demo.test','shulan@demo.test','qiming@demo.test','lingxi@demo.test',
    'nova@demo.test','yuanshan@demo.test','fangzhou@demo.test','xingtu@demo.test'
)
ON CONFLICT (user_id) DO NOTHING;

ALTER TABLE models ADD COLUMN monthly_quota_tokens BIGINT NOT NULL DEFAULT 100000000
    CHECK (monthly_quota_tokens > 0);

INSERT INTO models(name,status,monthly_quota_tokens) VALUES
    ('claude-3-5-sonnet','active',60000000),
    ('qwen-max','active',150000000),
    ('deepseek-v3','active',200000000),
    ('glm-4-plus','disabled',80000000)
ON CONFLICT (name) DO UPDATE SET
    status=EXCLUDED.status,
    monthly_quota_tokens=EXCLUDED.monthly_quota_tokens;

INSERT INTO model_prices(model,input_credits_per_1k,output_credits_per_1k) VALUES
    ('claude-3-5-sonnet',2100,8400),
    ('qwen-max',600,2200),
    ('deepseek-v3',280,980),
    ('glm-4-plus',520,1800)
ON CONFLICT (model) DO UPDATE SET
    input_credits_per_1k=EXCLUDED.input_credits_per_1k,
    output_credits_per_1k=EXCLUDED.output_credits_per_1k,
    updated_at=now();

INSERT INTO api_keys(user_id,name,key_hash,key_prefix,created_by,allowed_models,rate_limit_per_minute)
SELECT u.id,'Console demo key','demo-console-'||u.id,'sk-demo-',u.id,
       ARRAY['gpt-4o-mini','gpt-4o','claude-3-5-sonnet','qwen-max','deepseek-v3'],120
FROM users u
WHERE u.email IN (
    'yf@demo.test','shulan@demo.test','qiming@demo.test','lingxi@demo.test',
    'nova@demo.test','yuanshan@demo.test','fangzhou@demo.test','xingtu@demo.test'
)
ON CONFLICT (key_hash) DO NOTHING;

WITH source AS (
    SELECT k.id AS api_key_id,k.user_id,generate_series(1,120) AS n
    FROM api_keys k
    WHERE k.name='Console demo key'
)
INSERT INTO request_logs(
    user_id,api_key_id,request_id,trace_id,model,status,upstream_status,
    prompt_tokens,completion_tokens,total_tokens,latency_ms,error,stream,
    first_token_latency_ms,created_at
)
SELECT
    user_id,
    api_key_id,
    'demo-req-'||user_id||'-'||n,
    'demo-trace-'||user_id||'-'||n,
    (ARRAY['gpt-4o-mini','gpt-4o','claude-3-5-sonnet','qwen-max','deepseek-v3'])[1+(n%5)],
    CASE WHEN n%41=0 THEN 'canceled' WHEN n%17=0 THEN 'error' WHEN n%29=0 THEN 'partial_success' ELSE 'success' END,
    CASE WHEN n%17=0 THEN 502 ELSE 200 END,
    780+((n*137+user_id::integer*23)%3200),
    180+((n*211+user_id::integer*31)%1800),
    960+((n*349+user_id::integer*47)%4800),
    280+((n*97+user_id::integer*29)%2200),
    CASE WHEN n%17=0 THEN 'upstream timeout' ELSE NULL END,
    n%3=0,
    80+((n*31+user_id::integer)%420),
    now()-make_interval(hours=>n*6)
FROM source;

INSERT INTO price_versions(model,input_credits_per_1k,output_credits_per_1k,status,reason,created_by,approved_by,approved_at,published_at)
SELECT m.name,p.input_credits_per_1k,p.output_credits_per_1k,'published','控制台演示基线',
       super_user.id,ops_user.id,now()-interval '8 days',now()-interval '7 days'
FROM models m
JOIN model_prices p ON p.model=m.name
CROSS JOIN LATERAL (SELECT id FROM internal_users WHERE email='super@demo.test') super_user
CROSS JOIN LATERAL (SELECT id FROM internal_users WHERE email='ops@demo.test') ops_user
WHERE NOT EXISTS (
    SELECT 1 FROM price_versions v WHERE v.model=m.name AND v.status='published'
);

INSERT INTO operation_audits(actor_type,actor_user_id,target_type,target_user_id,resource_type,resource_id,action,detail,created_at)
SELECT 'internal',actor.id,'external',target.id,'user',target.id,action,'{"source":"ops_console_seed"}'::jsonb,now()-make_interval(hours=>hours_ago)
FROM (SELECT id FROM internal_users WHERE email='ops@demo.test') actor
CROSS JOIN (SELECT id FROM users WHERE email IN ('yf@demo.test','qiming@demo.test','nova@demo.test')) target
CROSS JOIN (VALUES (1,'role_review'),(7,'login_allowlist'),(18,'quota_adjust')) AS events(hours_ago,action);

CREATE INDEX request_logs_created_idx ON request_logs(created_at DESC);
