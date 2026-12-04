CREATE TABLE models (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT models_status_check CHECK (status IN ('active','disabled'))
);

CREATE TABLE request_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    trace_id TEXT NOT NULL,
    model TEXT NOT NULL,
    status TEXT NOT NULL,
    upstream_status INTEGER,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT request_logs_status_check CHECK (status IN ('success','error','canceled'))
);

CREATE INDEX request_logs_user_time_idx ON request_logs(user_id, created_at DESC);
CREATE INDEX request_logs_model_idx ON request_logs(model);
CREATE INDEX request_logs_status_idx ON request_logs(status);
CREATE INDEX request_logs_trace_idx ON request_logs(trace_id);

INSERT INTO models(name) VALUES ('gpt-4o-mini'), ('gpt-4o');
