import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Settings { mfa_required: boolean; ip_whitelist: string[]; session_minutes: number }
interface Member { id: number; email: string; display_name: string; role: string; status: string }
interface UserOrganization { organization: { id: number; name: string; code: string }; role: string }

export default function OrgSettings() {
  const { session } = useAuth();
  const token = session?.token ?? '';
  const [organizations, setOrganizations] = useState<UserOrganization[]>([]);
  const [organizationID, setOrganizationID] = useState<number | null>(null);
  const [role, setRole] = useState('member');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [members, setMembers] = useState<Member[]>([]);
  const [ipWhitelist, setIpWhitelist] = useState('');
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);

  const load = useCallback((orgID: number | null) => {
    if (!orgID) return;
    const query = `?organization_id=${orgID}`;
    request<Settings>(`/api/governance/settings${query}`, {}, token)
      .then(data => { setSettings(data); setIpWhitelist(data.ip_whitelist.join(', ')); })
      .catch(cause => setError(cause.message));
    request<{ items: Member[] }>(`/api/governance/members${query}`, {}, token)
      .then(data => setMembers(data.items))
      .catch(() => setMembers([]));
  }, [token]);

  useEffect(() => {
    request<{ items: UserOrganization[] }>('/api/organizations', {}, token)
      .then(data => {
        setOrganizations(data.items);
        const preferred = data.items.find(item => item.role === 'admin') ?? data.items[0];
        if (preferred) {
          setOrganizationID(preferred.organization.id);
          setRole(preferred.role);
          load(preferred.organization.id);
        }
      })
      .catch(cause => setError(cause.message));
  }, [token, load]);

  const selectOrganization = (id: number) => {
    const selected = organizations.find(item => item.organization.id === id);
    if (!selected) return;
    setOrganizationID(id);
    setRole(selected.role);
    setSettings(null);
    setMembers([]);
    setSaved(false);
    load(id);
  };

  const save = async (event: FormEvent) => {
    event.preventDefault(); setError(''); setSaved(false);
    if (!organizationID) return;
    try {
      const result = await request<Settings>(`/api/governance/settings?organization_id=${organizationID}`, {
        method: 'PUT',
        body: JSON.stringify({
          mfa_required: settings?.mfa_required ?? false,
          ip_whitelist: ipWhitelist.split(',').map(item => item.trim()).filter(Boolean),
          session_minutes: settings?.session_minutes ?? 1440
        })
      }, token);
      setSettings(result); setSaved(true);
    } catch (cause) { setError(cause instanceof Error ? cause.message : '保存设置失败'); }
  };

  return <div className="page">
    <div className="page-head"><div><h1>组织设置</h1><p>配置企业安全策略并管理成员角色</p></div></div>
    {error && <p className="form-error">{error}</p>}{saved && <p className="muted">设置已保存，变更已写入审计日志</p>}
    {!organizations.length ? <Card><p className="muted">当前账号没有客户组织上下文。个人 API Key 不继承组织设置。</p></Card> : <>
      <Card title="组织上下文">
        <select className="health-range" value={organizationID ?? ''} onChange={event => selectOrganization(Number(event.target.value))}>
          {organizations.map(item => <option key={item.organization.id} value={item.organization.id}>
            {item.organization.name}（{item.role === 'admin' ? '管理员' : '成员'}）
          </option>)}
        </select>
      </Card>
      <Card title="安全设置">
        <form className="settings-form" onSubmit={save}>
          <label><input type="checkbox" checked={settings?.mfa_required ?? false} onChange={event => setSettings(settings ? { ...settings, mfa_required: event.target.checked } : settings)} /> 强制 MFA</label>
          <label>IP 白名单<input value={ipWhitelist} onChange={event => setIpWhitelist(event.target.value)} placeholder="逗号分隔，留空为不限" /></label>
          <label>会话时长（分钟）<input value={settings?.session_minutes ?? 1440} inputMode="numeric" onChange={event => setSettings(settings ? { ...settings, session_minutes: Number(event.target.value) || 1440 } : settings)} /></label>
          <button type="submit" className="primary" disabled={role !== 'admin'}>{role === 'admin' ? '保存安全设置' : '仅管理员可保存'}</button>
        </form>
      </Card>
      <div className="section-heading"><h2>成员与角色</h2></div>
      <Card><table className="data-table"><thead><tr><th>姓名</th><th>邮箱</th><th>角色</th><th>状态</th></tr></thead><tbody>
        {members.map(member => <tr key={member.id}><td>{member.display_name}</td><td>{member.email}</td><td>{member.role === 'admin' ? '管理员' : '成员'}</td><td>{member.status}</td></tr>)}
      </tbody></table>{!members.length && <p className="muted">暂无成员</p>}</Card>
    </>}
  </div>;
}
