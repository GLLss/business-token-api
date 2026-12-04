import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Item { id: number; [key: string]: unknown }
type Items<T> = { items: T[] };
const formatTime = (value?: string | null) => value ? new Date(value).toLocaleString() : '--';

function useApi<T>(path: string, token: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => {
    request<T>(path, {}, token).then(setData).catch(cause => setError(cause instanceof Error ? cause.message : '加载失败'));
  }, [path, token]);
  useEffect(() => { load(); }, [load]);
  return { data, error, setError, load };
}

function DataTable({ columns, rows }: { columns: string[]; rows: Item[] }) {
  return (
    <Card>
      <table className="data-table">
        <thead><tr>{columns.map(column => <th key={column}>{column}</th>)}</tr></thead>
        <tbody>
          {rows.map(row => <tr key={row.id}>{columns.map(column => <td key={`${row.id}-${column}`}>{String(row[column] ?? '--')}</td>)}</tr>)}
        </tbody>
      </table>
      {!rows.length && <p className="muted">暂无数据</p>}
    </Card>
  );
}

export function OpsCustomers() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const [risk, setRisk] = useState('');
  const { data, error, setError, load } = useApi<Items<Item>>(`/api/ops/customers${risk ? `?risk=${risk}` : ''}`, token);
  const [detail, setDetail] = useState<Item | null>(null);
  const open = async (id: number) => {
    try { const result = await request<{ item: Item }>(`/api/ops/customers/${id}`, {}, token); setDetail(result.item); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '加载客户失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>客户与准入</h1><p>组织健康、额度与风险筛选</p></div>
      <select value={risk} onChange={event => { setRisk(event.target.value); }}><option value="">全部风险</option><option value="low">低</option><option value="medium">中</option><option value="high">高</option></select>
    </div>
    {error && <p className="form-error">{error}</p>}
    <button type="button" className="primary" onClick={load}>刷新</button>
    <h2>客户列表</h2>
    <DataTable columns={['name', 'status', 'health_score', 'risk_level', 'remaining_credits']} rows={data?.items ?? []} />
    <h2>客户详情</h2>
    <Card>{detail ? <div className="health-row">
      <span>套餐：{String(detail.plan)}</span><span>启用 Key：{String(detail.active_keys)}</span><span>席位：{String(detail.seats)}</span>
      <span>风控：{((detail.risk_actions as Item[]) ?? []).length}</span><span>审计：{((detail.audits as Item[]) ?? []).length}</span>
    </div> : <p className="muted">请点击客户查看详情</p>}
    <div style={{ marginTop: 16 }}>
      <button type="button" onClick={() => (data?.items ?? []).slice(0, 1).forEach(item => open(item.id))}>查看首个客户</button>
    </div></Card>
  </div>;
}

export function OpsPlans() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error } = useApi<Items<Item>>('/api/ops/plans', token);
  return <div className="page">
    <div className="page-head"><div><h1>商业与套餐</h1><p>套餐版本、权益模板与席位规则</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <DataTable columns={['code', 'name', 'status', 'price_credits', 'overflow_policy']} rows={data?.items ?? []} />
  </div>;
}

export function OpsPrices() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error, setError, load } = useApi<Items<Item>>('/api/ops/price-versions', token);
  const [model, setModel] = useState('gpt-4o-mini'); const [inputPrice, setInputPrice] = useState('150'); const [outputPrice, setOutputPrice] = useState('600'); const [reason, setReason] = useState('');
  const create = async (event: FormEvent) => {
    event.preventDefault();
    try {
      await request('/api/ops/price-versions', { method: 'POST', body: JSON.stringify({ model, input_credits_per_1k: Number(inputPrice), output_credits_per_1k: Number(outputPrice), reason }) }, token);
      setReason(''); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '创建失败'); }
  };
  const action = async (id: number, actionName: 'approve' | 'publish') => {
    try { await request(`/api/ops/price-versions/${id}/${actionName}`, { method: 'POST', body: JSON.stringify({}) }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '操作失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>价格版本</h1><p>价格修改必须双人审批并保留历史</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <Card title="创建价格版本"><form className="key-form" onSubmit={create}>
      <input value={model} onChange={event => setModel(event.target.value)} required /><input value={inputPrice} inputMode="numeric" onChange={event => setInputPrice(event.target.value)} required />
      <input value={outputPrice} inputMode="numeric" onChange={event => setOutputPrice(event.target.value)} required /><input value={reason} onChange={event => setReason(event.target.value)} placeholder="变更原因" required />
      <button type="submit" className="primary">创建</button>
    </form></Card>
    <h2>版本历史</h2>
    <DataTable columns={['model', 'input_credits_per_1k', 'output_credits_per_1k', 'status', 'reason']} rows={data?.items ?? []} />
    <Card>{(data?.items ?? []).map(item => <button key={item.id} type="button" onClick={() => action(item.id, 'approve')}>审批 #{item.id}</button>)}
      {(data?.items ?? []).map(item => <button key={`publish-${item.id}`} type="button" onClick={() => action(item.id, 'publish')}>发布 #{item.id}</button>)}
    </Card>
  </div>;
}

export function OpsRouting() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const channels = useApi<Items<Item>>('/api/ops/channels', token); const rules = useApi<Items<Item>>('/api/ops/routing-rules', token);
  return <div className="page">
    <div className="page-head"><div><h1>模型与路由</h1><p>模型渠道、路由策略与灰度命中</p></div></div>
    {channels.error && <p className="form-error">{channels.error}</p>}
    <h2>渠道</h2><DataTable columns={['name', 'base_url', 'status', 'weight', 'p95_latency_ms']} rows={channels.data?.items ?? []} />
    <h2>路由规则</h2><DataTable columns={['name', 'model', 'channel_id', 'org_scope', 'region_scope', 'key_scope', 'traffic_percent', 'enabled']} rows={rules.data?.items ?? []} />
  </div>;
}

export function OpsConfigs() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error, setError, load } = useApi<Items<Item>>('/api/ops/config-versions', token);
  const [name, setName] = useState(''); const [payload, setPayload] = useState('{}');
  const create = async (event: FormEvent) => {
    event.preventDefault();
    try {
      await request('/api/ops/config-versions', { method: 'POST', body: JSON.stringify({ name, payload: JSON.parse(payload) }) }, token); setName(''); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '创建失败'); }
  };
  const action = async (id: number, actionName: 'approve' | 'release' | 'rollback') => {
    try { await request(`/api/ops/config-versions/${id}/${actionName}`, { method: 'POST', body: JSON.stringify({}) }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '操作失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>配置发布</h1><p>版本快照、审批、发布与回滚</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <Card title="创建配置版本"><form className="key-form" onSubmit={create}>
      <input value={name} onChange={event => setName(event.target.value)} placeholder="版本名称" required /><input value={payload} onChange={event => setPayload(event.target.value)} required />
      <button type="submit" className="primary">创建</button>
    </form></Card>
    <h2>版本</h2><DataTable columns={['name', 'status', 'created_at']} rows={data?.items ?? []} />
    <Card>{(data?.items ?? []).map(item => <button key={item.id} type="button" onClick={() => action(item.id, 'approve')}>审批 #{item.id}</button>)}
      {(data?.items ?? []).map(item => <button key={`release-${item.id}`} type="button" onClick={() => action(item.id, 'release')}>发布 #{item.id}</button>)}
      {(data?.items ?? []).map(item => <button key={`rollback-${item.id}`} type="button" onClick={() => action(item.id, 'rollback')}>回滚 #{item.id}</button>)}
    </Card>
  </div>;
}

export function OpsReconciliation() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error, setError, load } = useApi<Items<Item>>('/api/ops/reconciliation/runs', token);
  const [runId, setRunId] = useState(''); const [differences, setDifferences] = useState<Item[]>([]);
  const run = async () => {
    try { await request('/api/ops/reconciliation/runs', { method: 'POST', body: JSON.stringify({ from: new Date(Date.now() - 86400000).toISOString(), until: new Date().toISOString() }) }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '对账失败'); }
  };
  const show = async (id: number) => {
    try { const result = await request<Items<Item>>(`/api/ops/reconciliation/runs/${id}/differences`, {}, token); setRunId(String(id)); setDifferences(result.items); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '加载差异失败'); }
  };
  const resolve = async (id: number, actionName: 'approve' | 'resolve' | 'reverse') => {
    try {
      await request(`/api/ops/reconciliation/differences/${id}/${actionName}`, { method: 'POST', body: JSON.stringify(actionName === 'approve' ? { reason: '人工复核' } : { status: 'manual_confirmed' }) }, token);
      if (runId) await show(Number(runId));
    } catch (cause) { setError(cause instanceof Error ? cause.message : '处理失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>对账中心</h1><p>幂等对账、差异确认与审批冲正</p></div><button type="button" className="primary" onClick={run}>发起对账</button></div>
    {error && <p className="form-error">{error}</p>}
    <h2>对账任务</h2><DataTable columns={['period_start', 'period_end', 'status', 'total_records', 'difference_count']} rows={data?.items ?? []} />
    <Card>{(data?.items ?? []).slice(0, 5).map(item => <button key={item.id} type="button" onClick={() => show(item.id)}>查看 #{item.id}</button>)}</Card>
    <h2>差异处理</h2>
    <DataTable columns={['difference_type', 'status', 'amount', 'created_at']} rows={differences} />
    <Card>{differences.map(item => <button key={item.id} type="button" onClick={() => resolve(item.id, 'approve')}>审批 #{item.id}</button>)}
      {differences.map(item => <button key={`resolve-${item.id}`} type="button" onClick={() => resolve(item.id, 'resolve')}>确认 #{item.id}</button>)}
      {differences.map(item => <button key={`reverse-${item.id}`} type="button" onClick={() => resolve(item.id, 'reverse')}>冲正 #{item.id}</button>)}
    </Card>
  </div>;
}

export function OpsRisk() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error, setError, load } = useApi<Items<Item>>('/api/ops/risk-controls', token);
  const [customerId, setCustomerId] = useState('1'); const [ruleName, setRuleName] = useState(''); const [action, setAction] = useState('restrict'); const [reason, setReason] = useState('');
  const create = async (event: FormEvent) => {
    event.preventDefault();
    try {
      await request('/api/ops/risk-controls', { method: 'POST', body: JSON.stringify({ customer_id: Number(customerId), rule_name: ruleName, action, reason }) }, token);
      setRuleName(''); setReason(''); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '创建失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>风控与安全</h1><p>风险组织限制、暂停与解除</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <Card title="新增风控"><form className="key-form" onSubmit={create}>
      <input value={customerId} inputMode="numeric" onChange={event => setCustomerId(event.target.value)} required /><input value={ruleName} onChange={event => setRuleName(event.target.value)} placeholder="规则名称" required />
      <select value={action} onChange={event => setAction(event.target.value)}><option value="restrict">限制</option><option value="pause">暂停</option><option value="release">解除</option></select>
      <input value={reason} onChange={event => setReason(event.target.value)} placeholder="原因" required /><button type="submit" className="primary">创建</button>
    </form></Card>
    <h2>风控记录</h2><DataTable columns={['customer_id', 'rule_name', 'action', 'status', 'reason', 'created_at']} rows={data?.items ?? []} />
  </div>;
}

export function OpsObservability() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const { data, error } = useApi<{ item: Record<string, number> }>('/api/ops/metrics?hours=24', token);
  return <div className="page">
    <div className="page-head"><div><h1>运行观测</h1><p>QPS、成功率、延迟、计费与积压</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <div className="metric-grid">
      <Card><span className="metric-label">QPS</span><strong className="metric-value">{data?.item.qps?.toFixed(2) ?? '0.00'}</strong></Card>
      <Card><span className="metric-label">成功率</span><strong className="metric-value">{((data?.item.success_rate ?? 1) * 100).toFixed(2)}%</strong></Card>
      <Card><span className="metric-label">P95 延迟</span><strong className="metric-value">{Math.round(data?.item.p95_latency_ms ?? 0)}ms</strong></Card>
      <Card><span className="metric-label">MQ 积压</span><strong className="metric-value">{data?.item.mq_lag ?? 0}</strong></Card>
    </div>
    <h2>指标明细</h2><Card><table className="data-table"><tbody>
      {Object.entries(data?.item ?? {}).map(([key, value]) => <tr key={key}><td>{key}</td><td>{value}</td></tr>)}
    </tbody></table>{!data && <p className="muted">暂无指标</p>}</Card>
    <p className="muted">更新时间：{formatTime(new Date().toISOString())}</p>
  </div>;
}
