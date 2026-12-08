import { useCallback, useEffect, useState } from 'react';
import Card from '../components/Card';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';

interface Overview {
  balance: { cash_micro_yuan: number; frozen_micro_yuan: number };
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
        <div className="page-head-actions"><button type="button" className="secondary" onClick={load}>刷新</button></div>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className="metric-grid">
        <Card><span className="metric-label">当前余额</span><strong className="metric-value">{overview?.available ?? 0}</strong><span className="metric-trend">可用 Credits</span></Card>
        <Card><span className="metric-label">现金余额（元）</span><strong className="metric-value">{overview ? (overview.balance.cash_micro_yuan / 1_000_000).toFixed(2) : "0.00"}</strong><span className="metric-trend">冻结 {((overview?.balance.frozen_micro_yuan ?? 0) / 1_000_000).toFixed(2)}</span></Card>
        <Card><span className="metric-label">冻结（元）</span><strong className="metric-value">{((overview?.balance.frozen_micro_yuan ?? 0) / 1_000_000).toFixed(2)}</strong><span className="metric-trend">预扣与待结算</span></Card>
        <Card><span className="metric-label">月消费金额（元）</span><strong className="metric-value">{((overview?.month_consumed ?? 0) / 1_000_000).toFixed(2)}</strong><span className="metric-trend">API 按量消费</span></Card>
      </div>
      <div className="section-heading"><h2>月账单概览</h2></div>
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
      <div className="section-heading"><h2>账务流水</h2></div>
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
