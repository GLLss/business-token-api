DELETE FROM reconciliation_runs
WHERE id IN (
    SELECT run_id FROM reconciliation_differences WHERE request_id='seed-demo-recon'
);
DELETE FROM price_versions
WHERE model='qwen-max' AND status='draft' AND reason='根据上游资源成本调整，等待财务复核';
DELETE FROM config_versions WHERE name='routing-policy-2026.12.04';
DELETE FROM routing_rules WHERE name IN ('route-claude-3-5-sonnet','route-qwen-max','route-deepseek-v3','route-glm-4-plus');
DELETE FROM model_channels WHERE name IN ('anthropic-compatible','domestic-multi-model');
ALTER TABLE model_channels DROP COLUMN IF EXISTS capabilities;
