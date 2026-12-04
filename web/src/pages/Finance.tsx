import { useCallback, useEffect, useState } from 'react';
import Card from '../components/Card';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';

interface Overview {
  balance: { cash_credits: number; grant_credits: number; frozen_credits: number };
  available: number;
  pending_usage: number;
  month_consumed: number;
  month_start: string;
  month_end: string;
  entries: Array<{ event_id: string; entry_type: string; credits: number; balance_after: number; created_at: string }>;
}

export default function Finance() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const [overview, setOverview] = useState<Overview | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => {
    request<Overview>('/api/finance/overview', {}, token)
      .then(setOverview)
      .catch(cause => setError(cause instanceof Error ? cause.message : '加载财务总览失败'));
  }, [token]);
  useEffect(() => { load(); }, [load]);
  if (error === 'permission denied') return <div className="page"><div className="page-head"><div><h1>财务总览</h1><p>当前角色无权访问该页面</p></div></div><Card><p className="muted">请联系组织管理员申请财务权限。</p></Card></div>;

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>财务总览</h1>
          <p>账期：{overview ? `${new Date(overview.month_start).toLocaleDateString()} 至 ${new Date(overview.month_end).toLocaleDateString()}` : '--'}</p>
        </div>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className="metric-grid">
        <Card><span className="metric-label">当前余额</span><strong className="metric-value">{overview?.available ?? 0}</strong><span className="metric-trend">可用 Credits</span></Card>
        <Card><span className="metric-label">现金 / 赠金</span><strong className="metric-value">{overview ? overview.balance.cash_credits + overview.balance.grant_credits : 0}</strong><span className="metric-trend">{overview?.balance.cash_credits ?? 0} / {overview?.balance.grant_credits ?? 0}</span></Card>
        <Card><span className="metric-label">冻结</span><strong className="metric-value">{overview?.balance.frozen_credits ?? 0}</strong><span className="metric-trend">预扣与待结算</span></Card>
        <Card><span className="metric-label">月消费金额</span><strong className="metric-value">{overview?.month_consumed ?? 0}</strong><span className="metric-trend">应付 Credits</span></Card>
      </div>
      <h2>月账单概览</h2>
      <Card>
        <table className="data-table">
          <thead><tr><th>项目</th><th>金额</th></tr></thead>
          <tbody>
            <tr><td>目录总价</td><td>{overview?.month_consumed ?? 0}</td></tr>
            <tr><td>消费总金额</td><td>{overview?.month_consumed ?? 0}</td></tr>
            <tr><td>应付金额</td><td>{overview?.month_consumed ?? 0}</td></tr>
            <tr><td>待结算用量</td><td>{overview?.pending_usage ?? 0}</td></tr>
          </tbody>
        </table>
      </Card>
      <h2>账务流水</h2>
      <Card>
        <table className="data-table">
          <thead><tr><th>时间</th><th>事件</th><th>类型</th><th>Credits</th><th>余额</th></tr></thead>
          <tbody>
            {overview?.entries.map(entry => (
              <tr key={entry.event_id}>
                <td>{new Date(entry.created_at).toLocaleString()}</td>
                <td>{entry.event_id}</td>
                <td>{entry.entry_type}</td>
                <td>{entry.credits}</td>
                <td>{entry.balance_after}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!overview?.entries.length && <p className="muted">暂无账务流水</p>}
      </Card>
    </div>
  );
}
