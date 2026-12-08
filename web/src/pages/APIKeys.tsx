import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface APIKey {
  id: number; user_id: number; org_id?: number; name: string; key_prefix: string; key_type: string;
  allowed_models: string[]; rate_limit_per_minute: number; status: string;
  expires_at?: string; last_used_at?: string; rotated_at?: string; created_at: string;
}
interface Audit { id: number; resource_type: string; resource_id: number; action: string; detail: Record<string, unknown>; created_at: string }
interface UserOrganization { organization: { id: number; name: string; code: string }; role: string }

export default function APIKeys() {
  const { session } = useAuth();
  const token = session?.token ?? localStorage.getItem('token') ?? '';
  const [items, setItems] = useState<APIKey[]>([]);
  const [organizations, setOrganizations] = useState<UserOrganization[]>([]);
  const [audits, setAudits] = useState<Audit[]>([]);
  const [secret, setSecret] = useState('');
  const [error, setError] = useState('');
  const [name, setName] = useState('');
  const [keyType, setKeyType] = useState('standard');
  const [allowedModels, setAllowedModels] = useState('');
  const [rateLimit, setRateLimit] = useState('60');
  const [expiresInDays, setExpiresInDays] = useState('');
  const [filterType, setFilterType] = useState('all');
  const [scope, setScope] = useState('personal');
  const [creating, setCreating] = useState(false);

  const load = useCallback(() => {
    request<{ items: APIKey[] }>('/api/api-keys', {}, token).then(data => setItems(data.items)).catch(cause => setError(cause.message));
    request<{ items: UserOrganization[] }>('/api/organizations', {}, token).then(data => setOrganizations(data.items)).catch(() => setOrganizations([]));
    request<{ items: Audit[] }>('/api/operation-audits?limit=20', {}, token).then(data => setAudits(data.items)).catch(() => setAudits([]));
  }, [token]);
  useEffect(() => { load(); }, [load]);

  const create = async (event: FormEvent) => {
    event.preventDefault(); setError('');
    try {
      const result = await request<{ item: APIKey; secret: string }>('/api/api-keys', {
        method: 'POST',
        body: JSON.stringify({
          name, key_type: keyType, allowed_models: allowedModels.split(',').map(item => item.trim()).filter(Boolean),
          organization_id: scope === 'personal' ? undefined : Number(scope),
          rate_limit_per_minute: Number(rateLimit) || 60, expires_in_days: Number(expiresInDays) || undefined
        })
      }, token);
      setSecret(result.secret); setName(''); setAllowedModels(''); setCreating(true); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '创建 API Key 失败'); }
  };

  const rotate = async (id: number) => {
    setError('');
    try {
      const result = await request<{ item: APIKey; secret: string }>(`/api/api-keys/${id}/rotate`, { method: 'POST' }, token);
      setSecret(result.secret); setCreating(true); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '轮换 API Key 失败'); }
  };

  const setStatus = async (id: number, status: 'active' | 'disabled') => {
    setError('');
    try { await request(`/api/api-keys/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '更新 API Key 失败'); }
  };

  const remove = async (id: number) => {
    setError('');
    try { await request(`/api/api-keys/${id}`, { method: 'DELETE' }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '删除 API Key 失败'); }
  };

  const visible = items.filter(item => filterType === 'all' || item.key_type === filterType);
  if (error === 'permission denied') return <div className="page"><div className="page-head"><div><h1>API Key</h1><p>当前角色无权访问该页面</p></div></div><Card><p className="muted">请联系组织管理员申请 API Key 管理权限。</p></Card></div>;
  return (
    <div className="page">
      <div className="page-head">
        <div><h1>API Key</h1><p>创建、轮换与停用访问凭据</p></div>
        <div className="page-head-actions">
          <button type="button" className="primary" onClick={() => { setSecret(''); setCreating(true); }}>创建 Key</button>
        </div>
      </div>

      {error && <p className="form-error">{error}</p>}

      <div className="page-toolbar">
        <label className="page-filter">
          <span>Key 类型</span>
          <select value={filterType} onChange={event => setFilterType(event.target.value)}>
            <option value="all">全部 Key</option><option value="standard">标准 Key</option><option value="coding_plan">Coding Plan Key</option>
          </select>
        </label>
        <span className="page-toolbar-meta">{visible.length} 个凭据</span>
      </div>
      <Card>
        <table className="data-table">
          <thead><tr><th>名称</th><th>类型</th><th>归属</th><th>前缀</th><th>模型权限</th><th>限流</th><th>状态</th><th>过期</th><th>操作</th></tr></thead>
          <tbody>
            {visible.map(item => (
              <tr key={item.id}>
                <td>{item.name}</td><td>{item.key_type === 'coding_plan' ? 'Coding Plan' : '标准'}</td><td>{item.org_id ? organizations.find(org => org.organization.id === item.org_id)?.organization.name ?? `组织 #${item.org_id}` : '个人'}</td><td>{item.key_prefix}</td>
                <td>{item.allowed_models.length ? item.allowed_models.join(', ') : '全部'}</td><td>{item.rate_limit_per_minute}/分钟</td>
                <td>{item.status === 'active' ? '启用' : item.status === 'disabled' ? '停用' : item.status}</td><td>{item.expires_at ? new Date(item.expires_at).toLocaleDateString() : '--'}</td>
                <td className="action-cell">
                  <button type="button" onClick={() => rotate(item.id)}>轮换</button>
                  {item.status === 'active' ? <button type="button" onClick={() => setStatus(item.id, 'disabled')}>禁用</button> : <button type="button" onClick={() => setStatus(item.id, 'active')}>启用</button>}
                  <button type="button" className="danger" onClick={() => remove(item.id)}>删除</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!visible.length && <p className="muted">暂无 API Key</p>}
      </Card>

      <div className="section-heading"><h2>操作审计</h2><span className="muted">最近 20 条变更</span></div>
      <Card>
        <table className="data-table"><thead><tr><th>时间</th><th>资源</th><th>操作</th><th>详情</th></tr></thead><tbody>
          {audits.map(item => <tr key={item.id}><td>{new Date(item.created_at).toLocaleString()}</td><td>{item.resource_type} #{item.resource_id}</td><td>{item.action}</td><td>{JSON.stringify(item.detail)}</td></tr>)}
        </tbody></table>
        {!audits.length && <p className="muted">暂无审计记录</p>}
      </Card>

      {creating && (
        <aside className="detail-drawer" aria-label="创建 API Key">
          <div className="drawer-head">
            <h3>创建 API Key</h3>
            <button type="button" className="secondary" onClick={() => { setCreating(false); setSecret(''); }}>关闭</button>
          </div>
          {secret ? (
            <div className="secret-panel">
              <span>明文仅本次展示一次，请立即保存</span>
              <code>{secret}</code>
            </div>
          ) : (
            <form className="settings-form" onSubmit={create}>
              <label>Key 名称<input value={name} onChange={event => setName(event.target.value)} required maxLength={64} /></label>
              <label>归属范围<select value={scope} onChange={event => setScope(event.target.value)}>
                <option value="personal">个人 Key（不关联组织）</option>
                {organizations.map(item => <option key={item.organization.id} value={item.organization.id}>{item.organization.name}（{item.role === 'admin' ? '管理员' : '成员'}）</option>)}
              </select></label>
              <label>Key 类型<select value={keyType} onChange={event => setKeyType(event.target.value)}>
                <option value="standard">标准 Key</option><option value="coding_plan">Coding Plan Key</option>
              </select></label>
              <label>允许访问的模型<input value={allowedModels} onChange={event => setAllowedModels(event.target.value)} placeholder="逗号分隔，留空表示全部模型" /></label>
              <label>每分钟限流<input value={rateLimit} onChange={event => setRateLimit(event.target.value)} inputMode="numeric" /></label>
              <label>有效天数<input value={expiresInDays} onChange={event => setExpiresInDays(event.target.value)} inputMode="numeric" placeholder="留空表示长期有效" /></label>
              {error && <p className="form-error">{error}</p>}
              <button type="submit" className="primary">创建 Key</button>
            </form>
          )}
        </aside>
      )}
    </div>
  );
}
