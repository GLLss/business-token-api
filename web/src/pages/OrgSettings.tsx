import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Settings { mfa_required: boolean; ip_whitelist: string[]; session_minutes: number }
interface Member { id: number; email: string; display_name: string; role: string; status: string }
export default function OrgSettings() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const [settings, setSettings] = useState<Settings | null>(null); const [members, setMembers] = useState<Member[]>([]);
  const [ipWhitelist, setIpWhitelist] = useState(''); const [error, setError] = useState(''); const [saved, setSaved] = useState(false);
  const load = useCallback(() => {
    request<Settings>('/api/governance/settings', {}, token).then(data => { setSettings(data); setIpWhitelist(data.ip_whitelist.join(', ')); }).catch(cause => setError(cause.message));
    request<{ items: Member[] }>('/api/governance/members', {}, token).then(data => setMembers(data.items)).catch(() => setMembers([]));
  }, [token]);
  useEffect(() => { load(); }, [load]);
  const save = async (event: FormEvent) => {
    event.preventDefault(); setError(''); setSaved(false);
    try {
      const result = await request<Settings>('/api/governance/settings', { method: 'PUT', body: JSON.stringify({
        mfa_required: settings?.mfa_required ?? false,
        ip_whitelist: ipWhitelist.split(',').map(item => item.trim()).filter(Boolean),
        session_minutes: settings?.session_minutes ?? 1440
      }) }, token);
      setSettings(result); setSaved(true);
    } catch (cause) { setError(cause instanceof Error ? cause.message : '保存设置失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>组织设置</h1><p>成员、角色与安全策略</p></div></div>
    {error && <p className="form-error">{error}</p>}{saved && <p className="muted">设置已保存，变更已写入审计日志</p>}
    <Card title="安全设置"><form className="settings-form" onSubmit={save}>
      <label><input type="checkbox" checked={settings?.mfa_required ?? false} onChange={event => setSettings(settings ? { ...settings, mfa_required: event.target.checked } : settings)} /> 强制 MFA</label>
      <label>IP 白名单<input value={ipWhitelist} onChange={event => setIpWhitelist(event.target.value)} placeholder="逗号分隔，留空为不限" /></label>
      <label>会话时长（分钟）<input value={settings?.session_minutes ?? 1440} inputMode="numeric" onChange={event => setSettings(settings ? { ...settings, session_minutes: Number(event.target.value) || 1440 } : settings)} /></label>
      <button type="submit" className="primary">保存安全设置</button>
    </form></Card>
    <h2>成员与角色</h2><Card><table className="data-table"><thead><tr><th>姓名</th><th>邮箱</th><th>角色</th><th>状态</th></tr></thead><tbody>
      {members.map(member => <tr key={member.id}><td>{member.display_name}</td><td>{member.email}</td><td>{member.role}</td><td>{member.status}</td></tr>)}
    </tbody></table>{!members.length && <p className="muted">暂无成员</p>}</Card>
  </div>;
}
