import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Center {
  balance: { cash_credits: number; grant_credits: number; frozen_credits: number; total: number; available: number };
  bills: Array<{ period_start: string; period_end: string; credits: number; requests: number }>;
  orders: Array<{ order_no: string; amount: number; status: string; external_id?: string; paid_at?: string }>;
  recharges: Array<{ order_no: string; amount: number; status: string; sync_status: string; external_id?: string; synced_at?: string }>;
}

export default function FinanceCenter() {
  const { session } = useAuth();
  const token = session?.token ?? '';
  const [center, setCenter] = useState<Center | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => {
    request<Center>('/api/finance-center', {}, token).then(setCenter).catch(cause => setError(cause.message));
  }, [token]);
  useEffect(() => { load(); }, [load]);

  const download = async () => {
    const response = await fetch('/api/finance-center/export.csv', { headers: token ? { Authorization: `Bearer ${token}` } : {} });
    if (!response.ok) { setError('导出财务数据失败'); return; }
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement('a'); link.href = url; link.download = 'finance-center.csv'; link.click(); URL.revokeObjectURL(url);
  };
  return (
    <div className="page">
      <div className="page-head"><div><h1>财务中心</h1><p>余额、账单、订单与充值明细</p></div>
        <button type="button" className="primary" onClick={download}>导出 CSV</button>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className="metric-grid">
        <Card><span className="metric-label">总余额</span><strong className="metric-value">{center?.balance.total ?? 0}</strong><span className="metric-trend">现金 + 赠金</span></Card>
        <Card><span className="metric-label">现金余额</span><strong className="metric-value">{center?.balance.cash_credits ?? 0}</strong><span className="metric-trend">充值来源</span></Card>
        <Card><span className="metric-label">赠金</span><strong className="metric-value">{center?.balance.grant_credits ?? 0}</strong><span className="metric-trend">平台赠送</span></Card>
        <Card><span className="metric-label">冻结 / 可用</span><strong className="metric-value">{center?.balance.frozen_credits ?? 0} / {center?.balance.available ?? 0}</strong><span className="metric-trend">账实一致</span></Card>
      </div>
      <h2>费用账单</h2><Card>
        <table className="data-table"><thead><tr><th>账期</th><th>费用</th><th>请求数</th></tr></thead><tbody>
          {center?.bills.map(item => <tr key={item.period_start}><td>{item.period_start.slice(0, 7)}</td><td>{item.credits}</td><td>{item.requests}</td></tr>)}
        </tbody></table>
        {!center?.bills.length && <p className="muted">当前账期暂无账单</p>}
      </Card>
      <h2>订单</h2><Card>
        <table className="data-table"><thead><tr><th>订单号</th><th>金额</th><th>状态</th><th>外部单号</th></tr></thead><tbody>
          {center?.orders.map(item => <tr key={item.order_no}><td>{item.order_no}</td><td>{item.amount}</td><td>{item.status}</td><td>{item.external_id ?? '--'}</td></tr>)}
        </tbody></table>
      </Card>
      <h2>充值明细</h2><Card>
        <table className="data-table"><thead><tr><th>订单号</th><th>金额</th><th>状态</th><th>同步状态</th></tr></thead><tbody>
          {center?.recharges.map(item => <tr key={item.order_no}><td>{item.order_no}</td><td>{item.amount}</td><td>{item.status}</td><td>{item.sync_status}</td></tr>)}
        </tbody></table>
      </Card>
    </div>
  );
}
