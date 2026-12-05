DROP INDEX IF EXISTS request_logs_created_idx;
DELETE FROM operation_audits WHERE detail->>'source'='ops_console_seed';
DELETE FROM request_logs WHERE request_id LIKE 'demo-req-%';
DELETE FROM api_keys WHERE key_hash LIKE 'demo-console-%';
DELETE FROM price_versions WHERE reason='控制台演示基线';
DELETE FROM models WHERE name IN ('claude-3-5-sonnet','qwen-max','deepseek-v3','glm-4-plus');
DELETE FROM balances WHERE user_id IN (SELECT id FROM users WHERE email IN (
    'yf@demo.test','shulan@demo.test','qiming@demo.test','lingxi@demo.test',
    'nova@demo.test','yuanshan@demo.test','fangzhou@demo.test','xingtu@demo.test'
));
DELETE FROM users WHERE email IN (
    'yf@demo.test','shulan@demo.test','qiming@demo.test','lingxi@demo.test',
    'nova@demo.test','yuanshan@demo.test','fangzhou@demo.test','xingtu@demo.test'
);
DELETE FROM internal_users WHERE email IN ('super@demo.test','ops@demo.test','finance-ops@demo.test');
ALTER TABLE models DROP COLUMN IF EXISTS monthly_quota_tokens;
