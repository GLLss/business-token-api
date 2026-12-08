import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Rule { id: number; name: string; metric: string; operator: string; threshold: number; duration_minutes: number; enabled: boolean }
interface Event { id: number; name: string; metric: string; value: number; status: string; triggered_at: string }
interface Notification { id: number; title: string; body: string; created_at: string }
const metricLabels: Record<string, string> = { credit_usage: '额度消耗', error_rate: '错误率', latency: '延迟', rate_limit: '限流命中' };

export default function Alerts() {
  const { session } = useAuth(); const token = session?.token ?? '';
  const [rules, setRules] = useState<Rule[]>([]); const [events, setEvents] = useState<Event[]>([]); const [notifications, setNotifications] = useState<Notification[]>([]);
  const [error, setError] = useState(''); const [name, setName] = useState(''); const [metric, setMetric] = useState('credit_usage');
  const [threshold, setThreshold] = useState('1000'); const [duration, setDuration] = useState('5');
  const load = useCallback(() => {
    request<{ rules: Rule[]; events: Event[]; notifications: Notification[] }>('/api/governance/alerts', {}, token)
      .then(data => { setRules(data.rules); setEvents(data.events); setNotifications(data.notifications); })
      .catch(cause => setError(cause.message));
  }, [token]);
  useEffect(() => { load(); }, [load]);
  const create = async (event: FormEvent) => {
    event.preventDefault(); setError('');
    try {
      await request('/api/governance/alerts', { method: 'POST', body: JSON.stringify({ name, metric, operator: 'gt', threshold: Number(threshold), duration_minutes: Number(duration) || 1, enabled: true }) }, token);
      setName(''); load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : '创建告警规则失败'); }
  };
  const toggle = async (rule: Rule) => {
    try { await request(`/api/governance/alerts/${rule.id}`, { method: 'PATCH', body: JSON.stringify({ enabled: !rule.enabled }) }, token); load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : '更新告警规则失败'); }
  };
  return <div className="page">
    <div className="page-head"><div><h1>告警中心</h1><p>额度、错误率、延迟与限流规则</p></div></div>
    {error && <p className="form-error">{error}</p>}
    <Card title="创建告警规则"><form className="key-form" onSubmit={create}>
      <input value={name} onChange={event => setName(event.target.value)} placeholder="规则名称" required maxLength={64} />
      <select value={metric} onChange={event => setMetric(event.target.value)}>{Object.entries(metricLabels).map(([value, title]) => <option key={value} value={value}>{title}</option>)}</select>
      <input value={threshold} onChange={event => setThreshold(event.target.value)} inputMode="numeric" placeholder="阈值" required />
      <input value={duration} onChange={event => setDuration(event.target.value)} inputMode="numeric" placeholder="持续时间/分钟" required />
      <button type="submit" className="primary">创建</button>
    </form></Card>
    <div className="section-heading"><h2>告警规则</h2></div><Card><table className="data-table"><thead><tr><th>名称</th><th>指标</th><th>阈值</th><th>持续</th><th>状态</th><th>操作</th></tr></thead><tbody>
      {rules.map(rule => <tr key={rule.id}><td>{rule.name}</td><td>{metricLabels[rule.metric]}</td><td>{rule.threshold}</td><td>{rule.duration_minutes} 分钟</td><td>{rule.enabled ? '启用' : '停用'}</td><td><button type="button" onClick={() => toggle(rule)}>{rule.enabled ? '停用' : '启用'}</button></td></tr>)}
    </tbody></table>{!rules.length && <p className="muted">暂无告警规则</p>}</Card>
    <div className="section-heading"><h2>触发记录</h2></div><Card><table className="data-table"><thead><tr><th>时间</th><th>规则</th><th>指标</th><th>值</th><th>状态</th></tr></thead><tbody>
      {events.map(item => <tr key={item.id}><td>{new Date(item.triggered_at).toLocaleString()}</td><td>{item.name}</td><td>{metricLabels[item.metric]}</td><td>{item.value}</td><td>{item.status}</td></tr>)}
    </tbody></table>{!events.length && <p className="muted">暂无触发记录</p>}</Card>
    <div className="section-heading"><h2>通知</h2></div><Card><table className="data-table"><thead><tr><th>时间</th><th>标题</th><th>内容</th></tr></thead><tbody>
      {notifications.map(item => <tr key={item.id}><td>{new Date(item.created_at).toLocaleString()}</td><td>{item.title}</td><td>{item.body}</td></tr>)}
    </tbody></table>{!notifications.length && <p className="muted">暂无通知</p>}</Card>
  </div>;
}
