-- Restore binding ratio column and demo binding cleanup.
DELETE FROM model_channel_bindings b USING models m
WHERE b.model_id=m.id AND m.name IN ('glm-5-4','glm-5-3','glm-5-3-flash','minimax-m4','minimax-m3-1-flash');
ALTER TABLE usage_requests ADD COLUMN IF NOT EXISTS ratio_micro BIGINT;
ALTER TABLE model_channel_bindings ADD COLUMN IF NOT EXISTS ratio_micro BIGINT NOT NULL DEFAULT 1000000 CHECK (ratio_micro > 0);
