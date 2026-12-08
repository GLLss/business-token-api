import { useCallback, useEffect, useState } from 'react';
import Card from '../components/Card';
import StatusPill from '../components/StatusPill';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';

interface Report {
  summary: {
    range: string;
    scope: string;
    used_credits: number;
    available_credits: number;
    total_credits: number;
    usage_ratio: number;
    reset_at: string;
    active_users: number;
    active_user_peak: number;
    requests: number;
    daily_average: number;
    rate_limit_per_minute: number;
  };
  heatmap: Array<{ day: string; requests: number; credits: number; active_users: number }>;
  members: Array<{ user_id: number; email: string; display_name: string; requests: number; credits: number }>;
  trend: Array<{ timestamp: string; requests: number; credits: number }>;
}

const rangeOptions = [
  { value: 'day', label: '当日' },
  { value: '7d', label: '近 7 天' },
  { value: '30d', label: '近 30 天' }
];

export default function Dashboard() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const canTeam = session?.role === 'admin';
  const [scope, setScope] = useState(canTeam ? 'team' : 'my');
  const [rangeName, setRangeName] = useState('7d');
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(() => {
    request<Report>(`/api/usage/report?scope=${scope}&range=${rangeName}`, {}, token)
      .then(setReport)
      .catch(cause => setError(cause instanceof Error ? cause.message : '加载团队用量失败'));
  }, [token, scope, rangeName]);

  useEffect(() => { load(); }, [load]);
  useEffect(() => { if (!canTeam) setScope('my'); }, [canTeam]);

  const summary = report?.summary;
  const maxHeatCredits = Math.max(1, ...(report?.heatmap.map(point => point.credits) ?? [0]));
  const maxTrendRequests = Math.max(1, ...(report?.trend.map(point => point.requests) ?? [0]));

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>用量概览</h1>
          <p>{scope === 'team' ? '查看团队调用、额度消耗与成员活跃情况' : '查看个人调用、额度消耗与使用趋势'}</p>
        </div>
        <div className="page-head-actions">
          {canTeam && (
            <select value={scope} onChange={event => setScope(event.target.value)} aria-label="查看范围">
              <option value="team">团队视图</option>
              <option value="my">我的视图</option>
            </select>
          )}
          <select value={rangeName} onChange={event => setRangeName(event.target.value)} aria-label="统计周期">
            {rangeOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
          <button type="button" className="secondary" onClick={() => window.print()}>导出报表</button>
          <button type="button" className="secondary" onClick={load}>刷新</button>
        </div>
      </div>

      {error && <p className="form-error">{error}</p>}

      <div className="metric-grid">
        <Card><span className="metric-label">已用 Credits</span><strong className="metric-value">{summary?.used_credits ?? 0}</strong><span className="metric-trend">日均 {summary?.daily_average ?? 0}</span></Card>
        <Card><span className="metric-label">可用 / 总量</span><strong className="metric-value">{summary?.available_credits ?? 0}</strong><span className="metric-trend">总额度 {summary?.total_credits ?? 0} · 使用率 {(summary ? summary.usage_ratio * 100 : 0).toFixed(2)}%</span></Card>
        <Card><span className="metric-label">请求 / 并发限流</span><strong className="metric-value">{summary?.requests ?? 0}</strong><span className="metric-trend">限流 {summary?.rate_limit_per_minute ?? 60}/分钟</span></Card>
        <Card><span className="metric-label">活跃用户 / 峰值</span><strong className="metric-value">{summary?.active_users ?? 0}</strong><span className="metric-trend">日活峰值 {summary?.active_user_peak ?? 0}</span></Card>
      </div>

      <div className="dashboard-primary-grid">
        <Card title="请求趋势">
          <div className="trend-chart" aria-label="请求量趋势">
            {report?.trend.map(point => (
              <div key={point.timestamp} className="trend-bar" style={{ height: `${Math.max(4, point.requests / maxTrendRequests * 120)}px` }} title={`${point.timestamp} · ${point.requests} 次`} />
            ))}
          </div>
          {!report?.trend.length && <p className="muted">暂无趋势数据</p>}
          <p className="muted">最近刷新：{new Date().toLocaleTimeString()}</p>
        </Card>

        <div className="dashboard-stack">
          <Card title="活跃度">
            <div className="heatmap" aria-label="活跃度热力图">
              {report?.heatmap.map(point => (
                <div key={point.day} className="heat-cell" style={{ opacity: Math.max(0.18, point.credits / maxHeatCredits) }}>
                  <span>{point.day.slice(5)}</span>
                  <strong>{point.credits}</strong>
                </div>
              ))}
            </div>
            {!report?.heatmap.length && <p className="muted">暂无热力图数据</p>}
          </Card>

          <Card title="系统状态">
            <div className="health-row">
              <StatusPill status="pass" label="账务幂等已启用" />
              <StatusPill status="pass" label="基础限流已启用" />
            </div>
            <p className="muted">额度重置时间：{summary ? new Date(summary.reset_at).toLocaleString() : '--'}</p>
          </Card>
        </div>
      </div>

      <div className="section-heading"><h2>{scope === 'team' ? '成员消耗排行' : '个人消耗明细'}</h2></div>
      <Card>
        <table className="data-table">
          <thead><tr><th>成员</th><th>邮箱</th><th>请求数</th><th>Credits</th></tr></thead>
          <tbody>
            {report?.members.map(member => (
              <tr key={member.user_id}>
                <td>{member.display_name}</td><td>{member.email}</td><td>{member.requests}</td><td>{member.credits}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!report?.members.length && <p className="muted">暂无排行数据</p>}
      </Card>
    </div>
  );
}
