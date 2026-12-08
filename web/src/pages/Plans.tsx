import { useCallback, useEffect, useState } from 'react';
import Card from '../components/Card';
import StatusPill from '../components/StatusPill';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';

interface Entitlement {
  period_type: string;
  period_start: string;
  reset_at: string;
  total_credits: number;
  remaining_credits: number;
}

interface Seat { id: number; seat_key: string; status: string; bound_at: string; quotas: Entitlement[] }
interface Booster { id: number; name: string; total_credits: number; remaining_credits: number; status: string; expires_at?: string }
interface Overview {
  plan: { id: number; code: string; name: string; status: string; price_credits: number; overflow_policy: string; expires_at?: string };
  balance: number;
  available: number;
  entitlements: Entitlement[];
  boosters: Booster[];
  seats: Seat[];
  warning?: string;
}

const periodNames: Record<string, string> = { five_hour: '5 小时', weekly: '周', monthly: '月' };

export default function Plans() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const [overview, setOverview] = useState<Overview | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => {
    request<Overview>('/api/billing/overview', {}, token)
      .then(setOverview)
      .catch(cause => setError(cause instanceof Error ? cause.message : '加载额度套餐失败'));
  }, [token]);
  useEffect(() => { load(); }, [load]);

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>额度与套餐</h1>
          <p>{overview ? `当前套餐：${overview.plan.name} · ${overview.plan.code}` : '正在加载套餐信息'}</p>
        </div>
        <div className="page-head-actions">
          <button type="button" className="secondary" onClick={load}>刷新</button>
        </div>
      </div>
      {error && <p className="form-error">{error}</p>}
      {overview?.warning && <Card><div className="health-row"><StatusPill status="warn" label={overview.warning} /></div></Card>}
      <div className="metric-grid">
        <Card><span className="metric-label">可用总额度</span><strong className="metric-value">{overview?.available ?? 0}</strong><span className="metric-trend">整数 credits</span></Card>
        <Card><span className="metric-label">账户余额</span><strong className="metric-value">{overview?.balance ?? 0}</strong><span className="metric-trend">现金 + 赠金</span></Card>
        <Card><span className="metric-label">套餐价格</span><strong className="metric-value">{overview?.plan.price_credits ?? 0}</strong><span className="metric-trend">credits / 周期</span></Card>
        <Card><span className="metric-label">溢出策略</span><strong className="metric-value">{overview?.plan.overflow_policy === 'pay_as_you_go' ? '按量付费' : '余额不足拒绝'}</strong><span className="metric-trend">到期：{overview?.plan.expires_at ? new Date(overview.plan.expires_at).toLocaleDateString() : '--'}</span></Card>
      </div>
      <div className="section-heading"><h2>周期权益</h2><span className="muted">按 5 小时、周、月窗口发放</span></div>
      <Card className="table-panel">
        <table className="data-table">
          <thead><tr><th>周期</th><th>总量</th><th>剩余</th><th>重置时间</th><th>使用率</th></tr></thead>
          <tbody>
            {overview?.entitlements.map(item => (
              <tr key={`${item.period_type}-${item.period_start}`}>
                <td>{periodNames[item.period_type] ?? item.period_type}</td>
                <td>{item.total_credits}</td><td>{item.remaining_credits}</td>
                <td>{new Date(item.reset_at).toLocaleString()}</td>
                <td>{item.total_credits ? ((1 - item.remaining_credits / item.total_credits) * 100).toFixed(2) : '0.00'}%</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!overview?.entitlements.length && <p className="muted">等待 Worker 发放当前周期权益</p>}
      </Card>
      <div className="section-heading"><h2>加油包</h2><span className="muted">套餐额度之外的补充额度</span></div>
      <Card className="table-panel">
        <table className="data-table"><thead><tr><th>名称</th><th>总量</th><th>剩余</th><th>到期</th></tr></thead><tbody>
          {overview?.boosters.map(item => <tr key={item.id}><td>{item.name}</td><td>{item.total_credits}</td><td>{item.remaining_credits}</td><td>{item.expires_at ? new Date(item.expires_at).toLocaleString() : '--'}</td></tr>)}
        </tbody></table>
        {!overview?.boosters.length && <p className="muted">暂无加油包</p>}
      </Card>
      <div className="section-heading"><h2>席位额度</h2><span className="muted">按绑定席位查看剩余权益</span></div>
      <Card>
        {overview?.seats.map(seat => (
          <div key={seat.id} className="quota-card">
            <strong>{seat.seat_key}</strong>
            <span className="muted">绑定时间：{new Date(seat.bound_at).toLocaleString()}</span>
            <div className="quota-grid">
              {seat.quotas.map(quota => <span key={`${quota.period_type}-${quota.period_start}`}>{periodNames[quota.period_type]}：{quota.remaining_credits}/{quota.total_credits}</span>)}
            </div>
          </div>
        ))}
        {!overview?.seats.length && <p className="muted">暂未绑定席位</p>}
      </Card>
    </div>
  );
}
