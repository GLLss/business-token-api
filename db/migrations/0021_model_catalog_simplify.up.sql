-- Model catalog simplification: remove the binding-level ratio (models route,
-- they do not re-price) and give every demo model a live channel.

ALTER TABLE model_channel_bindings DROP COLUMN IF EXISTS ratio_micro;
ALTER TABLE usage_requests DROP COLUMN IF EXISTS ratio_micro;

-- Demo v3 models must not ship without a channel binding.
INSERT INTO model_channel_bindings(model_id,channel_id,upstream_model_id,protocols,priority,weight,status)
SELECT m.id,c.id,m.name,ARRAY['openai_compatible']::TEXT[],100,100,'active'
FROM models m
JOIN channels c ON c.name='domestic-multi-model'
WHERE m.name IN ('glm-5-4','glm-5-3','glm-5-3-flash','minimax-m4','minimax-m3-1-flash')
ON CONFLICT (model_id,channel_id) DO NOTHING;
