#!/usr/bin/env node
import { performance } from 'node:perf_hooks';

const base = process.env.LOAD_TEST_BASE_URL ?? 'http://127.0.0.1:8080';
const apiKey = process.env.LOAD_TEST_API_KEY ?? '';
const concurrency = Number(process.env.LOAD_TEST_CONCURRENCY ?? 100);
const durationMs = Number(process.env.LOAD_TEST_DURATION_MS ?? 60_000);
const model = process.env.LOAD_TEST_MODEL ?? 'gpt-4o-mini';
const stream = process.env.LOAD_TEST_STREAM === 'true';

if (!apiKey) {
  console.error('LOAD_TEST_API_KEY is required');
  process.exit(1);
}

const startedAt = performance.now();
let requests = 0;
let errors = 0;
const latencies = [];

async function worker() {
  while (performance.now() - startedAt < durationMs) {
    const requestStart = performance.now();
    try {
      const response = await fetch(`${base}/v1/chat/completions`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${apiKey}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({ model, stream, messages: [{ role: 'user', content: 'Reply with ok' }], max_tokens: 8 }),
      });
      if (!response.ok) errors += 1;
      if (stream && response.body) await response.body.cancel();
      else await response.arrayBuffer();
    } catch {
      errors += 1;
    }
    latencies.push(performance.now() - requestStart);
    requests += 1;
  }
}

await Promise.all(Array.from({ length: concurrency }, worker));
latencies.sort((left, right) => left - right);
const elapsedSeconds = (performance.now() - startedAt) / 1000;
const percentile = value => latencies.length ? latencies[Math.min(latencies.length - 1, Math.floor(latencies.length * value))] : 0;
console.log(JSON.stringify({
  concurrency, elapsed_seconds: Number(elapsedSeconds.toFixed(2)), requests, errors,
  qps: Number((requests / elapsedSeconds).toFixed(2)), success_rate: Number((((requests - errors) / requests) || 0).toFixed(4)),
  latency_ms: { p50: Number(percentile(0.5).toFixed(2)), p95: Number(percentile(0.95).toFixed(2)), p99: Number(percentile(0.99).toFixed(2)) },
}, null, 2));
