import { useCallback, useEffect, useState } from 'react';
import Card from '../components/Card';
import StatusPill from '../components/StatusPill';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';

interface HealthReport {
  range: string;
  requests: number;
  success_requests: number;
  error_requests: number;
  canceled_requests: number;
  partial_requests: number;
  billing_uncertain_requests: number;
  stream_requests: number;
  upstream_disconnected: number;
  success_rate: number;
  latency_p95?: number;
  first_token_p95?: number;
  decode_tokens_per_second?: number;
  channel: { name: string; status: string };
  daily: Array<{ day: string; requests: number; success_rate: number; latency_p95?: number; first_token_p95?: number }>;
}

interface StreamMetrics { active: number; peak: number; total: number }

export default function SystemHealth() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const [rangeName, setRangeName] = useState('7d');
  const [report, setReport] = useState<HealthReport | null>(null);
  const [metrics, setMetrics] = useState<StreamMetrics | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(() => {
    request<HealthReport>(`/api/system/health?range=${rangeName}`, {}, token)
      .then(setReport)
      .catch(cause => setError(cause instanceof Error ? cause.message : '加载系统健康度失败'));
    request<StreamMetrics>('/api/system/stream-metrics', {}, token)
      .then(setMetrics)
      .catch(() => setMetrics(null));
  }, [token, rangeName]);

  useEffect(() => { load(); }, [load]);

  const maxRequests = Math.max(1, ...(report?.daily.map(point => point.requests) ?? [0]));
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>系统健康度</h1>
          <p>近 {rangeName === '30d' ? '30' : '7'} 天调用质量与流式连接状态</p>
        </div>
        <div className="page-head-actions">
          <select value={rangeName} onChange={event => setRangeName(event.target.value)} className="health-range" aria-label="健康度周期">
            <option value="7d">近 7 天</option>
            <option value="30d">近 30 天</option>
          </select>
        </div>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className="metric-grid">
        <Card><span className="metric-label">请求成功率</span><strong className="metric-value">{((report?.success_rate ?? 0) * 100).toFixed(2)}%</strong><span className="metric-trend">请求 {report?.requests ?? 0}</span></Card>
        <Card><span className="metric-label">API P95</span><strong className="metric-value">{report?.latency_p95 ? Math.round(report.latency_p95) : '--'}</strong><span className="metric-trend">毫秒</span></Card>
        <Card><span className="metric-label">首 Token P95</span><strong className="metric-value">{report?.first_token_p95 ? Math.round(report.first_token_p95) : '--'}</strong><span className="metric-trend">毫秒</span></Card>
        <Card><span className="metric-label">Decode 速度</span><strong className="metric-value">{report?.decode_tokens_per_second ? Math.round(report.decode_tokens_per_second) : '--'}</strong><span className="metric-trend">tokens/s</span></Card>
      </div>
      <div className="section-heading"><h2>流式连接监控</h2></div>
      <Card>
        <div className="health-row">
          <StatusPill status={metrics && metrics.active > 0 ? 'pass' : 'pass'} label={`活跃流 ${metrics?.active ?? 0}`} />
          <StatusPill status="pass" label={`累计流 ${metrics?.total ?? 0}`} />
          <StatusPill status={report && report.upstream_disconnected > 0 ? 'warn' : 'pass'} label={`上游断开 ${report?.upstream_disconnected ?? 0}`} />
          <StatusPill status={report && report.billing_uncertain_requests > 0 ? 'warn' : 'pass'} label={`计费不确定 ${report?.billing_uncertain_requests ?? 0}`} />
        </div>
        <p className="muted">Redis lease TTL 5 分钟；连接峰值 {metrics?.peak ?? 0}。</p>
      </Card>
      <div className="section-heading"><h2>请求量与延迟</h2></div>
      <Card>
        <div className="health-chart">
          {report?.daily.map(point => (
            <div key={point.day} className="health-column">
              <div className="health-bar" style={{ height: `${Math.max(4, point.requests / maxRequests * 120)}px` }} title={`${point.day} · ${point.requests} 次 · P95 ${point.latency_p95 ? Math.round(point.latency_p95) : '--'}ms`} />
              <span>{point.day.slice(5)}</span>
            </div>
          ))}
        </div>
        {!report?.daily.length && <p className="muted">暂无健康趋势数据</p>}
      </Card>
      <div className="section-heading"><h2>状态分布</h2></div>
      <Card>
        <table className="data-table">
          <thead><tr><th>状态</th><th>请求数</th></tr></thead>
          <tbody>
            <tr><td>成功</td><td>{report?.success_requests ?? 0}</td></tr>
            <tr><td>部分成功</td><td>{report?.partial_requests ?? 0}</td></tr>
            <tr><td>失败</td><td>{report?.error_requests ?? 0}</td></tr>
            <tr><td>取消</td><td>{report?.canceled_requests ?? 0}</td></tr>
            <tr><td>计费不确定</td><td>{report?.billing_uncertain_requests ?? 0}</td></tr>
          </tbody>
        </table>
      </Card>
    </div>
  );
}
