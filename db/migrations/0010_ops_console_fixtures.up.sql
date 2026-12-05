INSERT INTO model_channels(name,base_url,status,weight,p95_latency_ms,error_rate) VALUES
    ('anthropic-compatible','https://api.anthropic.com/v1','active',80,1120,0.0018),
    ('domestic-multi-model','https://api.example.cn/v1','active',100,760,0.0024)
ON CONFLICT (name) DO NOTHING;

INSERT INTO routing_rules(name,model,channel_id,org_scope,region_scope,key_scope,traffic_percent,enabled)
SELECT 'route-'||m.name,m.name,c.id,'*','cn-east','*',100,true
FROM models m
JOIN model_channels c ON (
    (m.name IN ('claude-3-5-sonnet') AND c.name='anthropic-compatible')
    OR (m.name IN ('qwen-max','deepseek-v3','glm-4-plus') AND c.name='domestic-multi-model')
)
WHERE NOT EXISTS (
    SELECT 1 FROM routing_rules r WHERE r.model=m.name AND r.channel_id=c.id
);

ALTER TABLE model_channels ADD COLUMN IF NOT EXISTS capabilities TEXT;
UPDATE model_channels SET capabilities='OpenAI compatible · streaming · tool use'
WHERE name='default-openai-compatible' AND capabilities IS NULL;
UPDATE model_channels SET capabilities='Messages compatible · streaming'
WHERE name='anthropic-compatible' AND capabilities IS NULL;
UPDATE model_channels SET capabilities='OpenAI compatible · domestic routing'
WHERE name='domestic-multi-model' AND capabilities IS NULL;

INSERT INTO config_versions(name,payload,snapshot,status,created_by)
SELECT 'routing-policy-2026.12.04',
       '{"routing":{"region":"cn-east","failover":"manual"},"limits":{"max_retries":2}}'::jsonb,
       '{"routing":{"region":"cn-east","failover":"manual"},"limits":{"max_retries":2}}'::jsonb,
       'draft',
       (SELECT id FROM internal_users WHERE email='ops@demo.test')
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE name='routing-policy-2026.12.04'
);

INSERT INTO price_versions(model,input_credits_per_1k,output_credits_per_1k,status,reason,created_by)
SELECT 'qwen-max',640,2350,'draft','根据上游资源成本调整，等待财务复核',
       (SELECT id FROM internal_users WHERE email='ops@demo.test')
WHERE NOT EXISTS (
    SELECT 1 FROM price_versions WHERE model='qwen-max' AND status='draft'
);

WITH run AS (
    INSERT INTO reconciliation_runs(period_start,period_end,status,total_records,difference_count)
    VALUES(now()-interval '1 day',now(),'completed',120,1)
    RETURNING id
)
INSERT INTO reconciliation_differences(run_id,user_id,request_id,difference_type,amount,status)
SELECT run.id,u.id,'seed-demo-recon','missing_billing',1840,'open'
FROM run CROSS JOIN (SELECT id FROM users WHERE email='qiming@demo.test') u;
