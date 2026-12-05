ALTER TABLE api_keys ADD COLUMN key_type TEXT NOT NULL DEFAULT 'standard';
ALTER TABLE api_keys ADD COLUMN allowed_models TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE api_keys ADD COLUMN rate_limit_per_minute INTEGER NOT NULL DEFAULT 60 CHECK (rate_limit_per_minute > 0);
ALTER TABLE api_keys ADD COLUMN expires_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD COLUMN last_used_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD COLUMN rotated_at TIMESTAMPTZ;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_type_check CHECK (key_type IN ('standard','coding_plan'));

CREATE TABLE operation_audits (
    id BIGSERIAL PRIMARY KEY,
    actor_type TEXT NOT NULL,
    actor_user_id BIGINT NOT NULL,
    target_type TEXT,
    target_user_id BIGINT,
    resource_type TEXT NOT NULL,
    resource_id BIGINT,
    action TEXT NOT NULL,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT operation_audit_actor_type_check CHECK (actor_type IN ('internal','external')),
    CONSTRAINT operation_audit_target_type_check CHECK (target_type IS NULL OR target_type IN ('internal','external'))
);
CREATE INDEX operation_audits_actor_idx ON operation_audits(actor_user_id, created_at DESC);
CREATE INDEX operation_audits_resource_idx ON operation_audits(resource_type, resource_id, created_at DESC);
