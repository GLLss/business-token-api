ALTER TABLE models
    ADD COLUMN display_name TEXT,
    ADD COLUMN protocols TEXT[] NOT NULL DEFAULT ARRAY['openai_compatible']::TEXT[],
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
UPDATE models SET display_name=name;
ALTER TABLE models ALTER COLUMN display_name SET NOT NULL;
ALTER TABLE models
    ADD CONSTRAINT models_protocol_check CHECK (
        protocols <> ARRAY[]::TEXT[] AND protocols <@ ARRAY['openai_compatible','anthropic']::TEXT[]
    );

-- A channel owns upstream connection settings and can be reused by many models.
ALTER TABLE model_channels RENAME TO channels;
ALTER TABLE channels
    ADD COLUMN code TEXT,
    ADD COLUMN api_key_last4 TEXT NOT NULL DEFAULT '',
    ADD COLUMN api_key_encoding TEXT NOT NULL DEFAULT 'plain',
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
UPDATE channels SET code = lower(regexp_replace(name, '[^A-Za-z0-9]+', '-', 'g')) || '-' || id;
UPDATE channels SET api_key_last4 = right(api_key, 4) WHERE api_key <> '';
ALTER TABLE channels ALTER COLUMN code SET NOT NULL;
CREATE UNIQUE INDEX channels_code_unique ON channels(code);

-- The binding is the routing fact. Protocol filtering happens here, never by translating requests.
CREATE TABLE model_channel_bindings (
    id BIGSERIAL PRIMARY KEY,
    model_id BIGINT NOT NULL REFERENCES models(id) ON DELETE CASCADE,
    channel_id BIGINT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    upstream_model_id TEXT NOT NULL,
    protocols TEXT[] NOT NULL,
    ratio_micro BIGINT NOT NULL DEFAULT 1000000 CHECK (ratio_micro > 0),
    priority INTEGER NOT NULL DEFAULT 100,
    weight INTEGER NOT NULL DEFAULT 100 CHECK (weight BETWEEN 0 AND 10000),
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT model_channel_binding_protocol_check CHECK (
        protocols <> ARRAY[]::TEXT[] AND protocols <@ ARRAY['openai_compatible','anthropic']::TEXT[]
    ),
    CONSTRAINT model_channel_binding_status_check CHECK (status IN ('active','disabled'))
);
CREATE UNIQUE INDEX model_channel_bindings_model_channel_unique ON model_channel_bindings(model_id, channel_id);
CREATE INDEX model_channel_bindings_route_idx ON model_channel_bindings(model_id, status, priority, weight);

INSERT INTO model_channel_bindings(model_id,channel_id,upstream_model_id,protocols,ratio_micro,priority,weight,status)
SELECT DISTINCT ON (m.id, r.channel_id)
       m.id, r.channel_id,
       COALESCE(NULLIF(r.upstream_model,''), m.name),
       CASE WHEN COALESCE(c.capabilities,'') ILIKE '%message%' THEN ARRAY['anthropic']::TEXT[] ELSE ARRAY['openai_compatible']::TEXT[] END,
       1000000, c.priority, c.weight,
       CASE WHEN r.enabled AND c.enabled AND c.status='active' THEN 'active' ELSE 'disabled' END
FROM routing_rules r
JOIN models m ON m.name=r.model
JOIN channels c ON c.id=r.channel_id
ORDER BY m.id, r.channel_id, r.id DESC;

-- Pricing versions are always owned by one public model.
ALTER TABLE price_versions RENAME TO model_price_versions;
ALTER TABLE model_price_versions DROP CONSTRAINT IF EXISTS price_version_status_check;
UPDATE model_price_versions SET status='draft' WHERE status='approved';
UPDATE model_price_versions SET status='retired' WHERE status='rejected';
UPDATE model_price_versions SET status='active' WHERE status='published';
ALTER TABLE model_price_versions
    ADD CONSTRAINT model_price_version_status_check CHECK (status IN ('draft','active','retired'));
ALTER TABLE model_price_versions
    ADD COLUMN version_no BIGINT,
    ADD COLUMN cache_write_micro_credits_per_million BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN effective_at TIMESTAMPTZ NOT NULL DEFAULT now();
WITH numbered AS (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY model ORDER BY created_at, id) AS version_no
    FROM model_price_versions
)
UPDATE model_price_versions p SET version_no=n.version_no FROM numbered n WHERE p.id=n.id;
ALTER TABLE model_price_versions ALTER COLUMN version_no SET NOT NULL;
ALTER TABLE model_price_versions
    ADD CONSTRAINT model_price_versions_model_version_unique UNIQUE (model, version_no);
CREATE UNIQUE INDEX model_price_versions_one_active_idx
    ON model_price_versions(model) WHERE status='active';
ALTER TABLE model_price_versions RENAME COLUMN cache_micro_credits_per_million TO cache_read_micro_credits_per_million;
ALTER TABLE model_price_versions
    DROP COLUMN input_credits_per_1k,
    DROP COLUMN output_credits_per_1k;

ALTER TABLE usage_requests
    ADD COLUMN protocol TEXT NOT NULL DEFAULT 'openai_compatible',
    ADD COLUMN channel_id BIGINT,
    ADD COLUMN binding_id BIGINT,
    ADD COLUMN price_version_id BIGINT REFERENCES model_price_versions(id),
    ADD COLUMN ratio_micro BIGINT,
    ADD COLUMN cache_write_tokens BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN model_snapshot JSONB;
ALTER TABLE usage_requests
    ADD CONSTRAINT usage_requests_protocol_check CHECK (protocol IN ('openai_compatible','anthropic'));
CREATE INDEX usage_requests_binding_idx ON usage_requests(binding_id, created_at DESC);
CREATE INDEX usage_requests_protocol_idx ON usage_requests(protocol, created_at DESC);
