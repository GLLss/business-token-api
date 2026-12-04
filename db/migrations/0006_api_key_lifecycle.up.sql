ALTER TABLE api_keys ADD COLUMN key_type TEXT NOT NULL DEFAULT 'standard';
ALTER TABLE api_keys ADD COLUMN allowed_models TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE api_keys ADD COLUMN rate_limit_per_minute INTEGER NOT NULL DEFAULT 60 CHECK (rate_limit_per_minute > 0);
ALTER TABLE api_keys ADD COLUMN expires_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD COLUMN last_used_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD COLUMN rotated_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_type_check CHECK (key_type IN ('standard','coding_plan'));

CREATE TABLE operation_audits (
    id BIGSERIAL PRIMARY KEY,
    actor_user_id BIGINT NOT NULL REFERENCES users(id),
    target_user_id BIGINT REFERENCES users(id),
    resource_type TEXT NOT NULL,
    resource_id BIGINT,
    action TEXT NOT NULL,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX operation_audits_actor_idx ON operation_audits(actor_user_id, created_at DESC);
CREATE INDEX operation_audits_resource_idx ON operation_audits(resource_type, resource_id, created_at DESC);
