WITH source AS (
    SELECT k.id AS api_key_id,k.user_id,generate_series(1,84) AS n
    FROM api_keys k
    WHERE k.name='Console demo key'
)
INSERT INTO request_logs(
    user_id,api_key_id,request_id,trace_id,model,status,upstream_status,
    prompt_tokens,completion_tokens,total_tokens,latency_ms,error,stream,
    first_token_latency_ms,created_at
)
SELECT
    user_id,
    api_key_id,
    'demo-live-'||user_id||'-'||n,
    'demo-live-trace-'||user_id||'-'||n,
    (ARRAY['gpt-4o-mini','gpt-4o','claude-3-5-sonnet','qwen-max','deepseek-v3'])[1+(n%5)],
    CASE WHEN n%71=0 THEN 'canceled' WHEN n%19=0 THEN 'error' WHEN n%37=0 THEN 'partial_success' ELSE 'success' END,
    CASE WHEN n%19=0 THEN 502 ELSE 200 END,
    640+((n*131+user_id::integer*19)%3800),
    140+((n*197+user_id::integer*29)%2100),
    820+((n*331+user_id::integer*43)%5600),
    240+((n*89+user_id::integer*31)%2100),
    CASE WHEN n%19=0 THEN 'upstream timeout' ELSE NULL END,
    n%4=0,
    70+((n*23+user_id::integer)%390),
    now()-make_interval(hours=>n*2)
FROM source;
