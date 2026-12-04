ALTER TABLE request_logs DROP CONSTRAINT request_logs_status_check;
ALTER TABLE request_logs ADD CONSTRAINT request_logs_status_check
    CHECK (status IN ('success','error','canceled','partial_success','billing_uncertain'));
ALTER TABLE request_logs ADD COLUMN stream BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE request_logs ADD COLUMN first_token_latency_ms INTEGER;
ALTER TABLE request_logs ADD COLUMN upstream_disconnected BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX request_logs_stream_time_idx ON request_logs(stream, created_at DESC) WHERE stream;
CREATE INDEX request_logs_status_time_idx ON request_logs(status, created_at DESC);

CREATE TABLE request_state_events (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    from_status TEXT NOT NULL,
    to_status TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX request_state_events_request_idx ON request_state_events(request_id, created_at);
