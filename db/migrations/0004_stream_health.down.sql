DROP TABLE IF EXISTS request_state_events;
DROP INDEX IF EXISTS request_logs_status_time_idx;
DROP INDEX IF EXISTS request_logs_stream_time_idx;
ALTER TABLE request_logs DROP COLUMN IF EXISTS upstream_disconnected;
ALTER TABLE request_logs DROP COLUMN IF EXISTS first_token_latency_ms;
ALTER TABLE request_logs DROP COLUMN IF EXISTS stream;
ALTER TABLE request_logs DROP CONSTRAINT request_logs_status_check;
ALTER TABLE request_logs ADD CONSTRAINT request_logs_status_check
    CHECK (status IN ('success','error','canceled'));
