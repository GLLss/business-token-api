import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface RequestLog {
  id: number;
  api_key_id: number;
  request_id: string;
  trace_id: string;
  model: string;
  status: string;
  upstream_status?: number;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  latency_ms: number;
  stream: boolean;
  first_token_latency_ms?: number;
  upstream_disconnected: boolean;
  error?: string;
  created_at: string;
}

const statusOptions = [
  { value: '', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'partial_success', label: '部分成功' },
  { value: 'billing_uncertain', label: '计费不确定' },
  { value: 'error', label: '失败' },
  { value: 'canceled', label: '取消' }
];

export default function RequestLogs() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const [items, setItems] = useState<RequestLog[]>([]);
  const [selected, setSelected] = useState<RequestLog | null>(null);
  const [model, setModel] = useState('');
  const [status, setStatus] = useState('');
  const [apiKeyId, setApiKeyId] = useState('');
  const [hours, setHours] = useState('24');
  const [error, setError] = useState('');

  const load = useCallback(() => {
    const params = new URLSearchParams();
    if (model) params.set('model', model);
    if (status) params.set('status', status);
    if (apiKeyId) params.set('api_key_id', apiKeyId);
    if (hours) params.set('since', new Date(Date.now() - Number(hours) * 3600_000).toISOString());
    request<{ items: RequestLog[] }>(`/api/request-logs?${params}`, {}, token)
      .then(data => setItems(data.items))
      .catch(cause => setError(cause instanceof Error ? cause.message : '加载请求明细失败'));
  }, [token, model, status, apiKeyId, hours]);

  useEffect(() => {
    load();
  }, [load]);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    load();
  };

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>请求明细</h1>
          <p>查看模型调用状态、耗时与 Token 消耗</p>
        </div>
        <div className="page-head-actions">
          <button type="button" className="secondary" onClick={load}>刷新</button>
        </div>
      </div>
      <div className="page-toolbar">
        <form className="filter-grid" onSubmit={submit}>
          <input value={model} onChange={event => setModel(event.target.value)} placeholder="模型" />
          <select value={status} onChange={event => setStatus(event.target.value)}>
            {statusOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
          <input value={apiKeyId} onChange={event => setApiKeyId(event.target.value)} placeholder="Key ID" inputMode="numeric" />
          <select value={hours} onChange={event => setHours(event.target.value)}>
            <option value="1">最近 1 小时</option>
            <option value="24">最近 24 小时</option>
            <option value="168">最近 7 天</option>
          </select>
          <button type="submit" className="primary">查询</button>
        </form>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className="section-heading"><h2>调用列表</h2><span className="muted">{items.length} 条记录</span></div>
      <Card>
        <table className="data-table clickable">
          <thead>
            <tr><th>时间</th><th>模型</th><th>状态</th><th>Tokens</th><th>延迟</th><th>首 Token</th><th>request_id</th></tr>
          </thead>
          <tbody>
            {items.map(item => (
              <tr key={item.id} onClick={() => setSelected(item)}>
                <td>{new Date(item.created_at).toLocaleString()}</td>
                <td>{item.model}</td>
                <td>{item.status}</td>
                <td>{item.total_tokens}</td>
                <td>{item.latency_ms} ms</td>
                <td>{item.first_token_latency_ms ? `${item.first_token_latency_ms} ms` : '--'}</td>
                <td>{item.request_id}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!items.length && <p className="muted">暂无请求记录</p>}
      </Card>
      {selected && (
        <aside className="detail-drawer" aria-label="请求详情">
          <div className="drawer-head">
            <h3>请求详情</h3>
            <button type="button" onClick={() => setSelected(null)}>关闭</button>
          </div>
          <dl>
            <dt>request_id</dt><dd>{selected.request_id}</dd>
            <dt>trace_id</dt><dd><Link to={`/console/trace/${selected.trace_id}`}>{selected.trace_id}</Link></dd>
            <dt>模型</dt><dd>{selected.model}</dd>
            <dt>状态</dt><dd>{selected.status}</dd>
            <dt>上游状态</dt><dd>{selected.upstream_status ?? '--'}</dd>
            <dt>Prompt tokens</dt><dd>{selected.prompt_tokens}</dd>
            <dt>Completion tokens</dt><dd>{selected.completion_tokens}</dd>
            <dt>Total tokens</dt><dd>{selected.total_tokens}</dd>
            <dt>延迟</dt><dd>{selected.latency_ms} ms</dd>
            <dt>错误</dt><dd>{selected.error || '--'}</dd>
            <dt>Key ID</dt><dd>{selected.api_key_id}</dd>
            <dt>流式</dt><dd>{selected.stream ? '是' : '否'}</dd>
            <dt>上游断开</dt><dd>{selected.upstream_disconnected ? '是' : '否'}</dd>
          </dl>
        </aside>
      )}
    </div>
  );
}
