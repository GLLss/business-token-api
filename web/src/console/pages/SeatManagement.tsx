import { useState } from 'react';
import { request } from '../../lib/api';
import { useOpsRequest, useToast, formatDateTime } from '../../ops/components';
import type { OrgMember, OrgSeatOverview, UserOrganizationItem } from '../types';

const seatStatusLabels: Record<string, string> = { active: '使用中', unbound: '已释放', disabled: '已禁用' };

export default function SeatManagementPage({ token, planType, label }: {
  token: string;
  planType: 'coding_plan' | 'token_plan';
  label: string;
}) {
  const notify = useToast();
  const [selectedUser, setSelectedUser] = useState('');
  const [projectID, setProjectID] = useState('');
  const [busy, setBusy] = useState(false);

  const orgs = useOpsRequest<{ items: UserOrganizationItem[] }>('/api/organizations', token);
  const org = orgs.data?.items?.[0];
  const orgID = org?.organization.id;
  const isOrgAdmin = org?.role === 'admin';

  const overview = useOpsRequest<{ item: OrgSeatOverview }>(
    orgID ? `/api/organizations/${orgID}/seats?seat_type=${planType}` : null, token);
  const members = useOpsRequest<{ items: OrgMember[] }>('/api/governance/members', token);

  const item = overview.data?.item;
  const allocated = item?.allocated_seats ?? 0;
  const total = item?.total_seats ?? 0;
  const percent = total > 0 ? Math.min(100, Math.round((allocated / total) * 100)) : 0;
  const activeSeats = item?.seats.filter(seat => seat.status === 'active') ?? [];

  const allocatableMembers = (members.data?.items ?? []).filter(
    member => !activeSeats.some(seat => seat.user_id === member.id));

  const reload = () => { overview.reload(); orgs.reload(); };

  const allocate = async () => {
    if (!orgID || !selectedUser) return;
    setBusy(true);
    try {
      const seat = await request<{ item: { display_name: string } }>(`/api/organizations/${orgID}/seats`, {
        method: 'POST',
        body: JSON.stringify({ user_id: Number(selectedUser), seat_type: planType, project_id: projectID })
      }, token);
      notify({ tone: 'success', title: '席位分配成功', message: `已为 ${seat.item.display_name} 分配 ${label} 席位` });
      setSelectedUser('');
      setProjectID('');
      reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '席位分配失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const release = async (seat: { id: number; display_name: string }) => {
    if (!orgID) return;
    setBusy(true);
    try {
      await request(`/api/organizations/${orgID}/seats/${seat.id}`, { method: 'DELETE' }, token);
      notify({ tone: 'success', title: '席位已释放', message: `${seat.display_name} 的席位已释放，额度已回收` });
      reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '席位释放失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="gw-page console-page user-plan-page">
      <div className="gw-user-grid">
        <article className="gw-plan-hero">
          <div className="gw-plan-eyebrow">{label}席位</div>
          <h2 className="gw-plan-title">席位分配
            {item?.subscription && <span className={`gw-status-badge${item.subscription.status === 'active' ? '' : ' is-warning'}`}>订阅生效中</span>}
          </h2>
          <p className="gw-plan-note">将订阅席位分配给组织成员，成员获得对应额度与限流配额。</p>
        </article>
        <aside className="gw-seat-card">
          <div className="gw-seat-head">
            <div><div className="gw-seat-label">使用中 / 已购席位</div><div className="gw-seat-value">{allocated}<small> / {total}</small></div></div>
          </div>
          <div className="gw-seat-track" role="progressbar" aria-label={`${label} 席位使用率`} aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${percent}%` }} /></div>
          <div className="gw-quota-meta"><span>已分配 {allocated}</span><span>待分配 {Math.max(total - allocated, 0)}</span></div>
        </aside>
      </div>

      {isOrgAdmin && (
        <div className="gw-data-panel">
          <div className="gw-toolbar"><span className="gw-toolbar-meta">分配席位</span><div className="gw-toolbar-spacer" /></div>
          <div className="gw-seat-form">
            <label>
              <span>组织成员</span>
              <select value={selectedUser} onChange={event => setSelectedUser(event.target.value)} disabled={!allocatableMembers.length}>
                <option value="">{allocatableMembers.length ? '选择成员…' : '所有成员已有席位'}</option>
                {allocatableMembers.map(member => (
                  <option key={member.id} value={member.id}>{member.display_name}（{member.email}）</option>
                ))}
              </select>
            </label>
            <label>
              <span>项目标识（可选）</span>
              <input value={projectID} onChange={event => setProjectID(event.target.value)} maxLength={128} placeholder="例如：team-alpha" />
            </label>
            <button className="gw-button gw-button-accent" type="button" disabled={busy || !selectedUser || !orgID || total > 0 && allocated >= total}
              onClick={allocate}>{busy ? '处理中…' : '分配席位'}</button>
          </div>
          {total > 0 && allocated >= total && <p className="gw-form-hint">席位已用满，如需增加请联系商务增购。</p>}
        </div>
      )}

      <div className="gw-data-panel">
        <div className="gw-toolbar"><span className="gw-toolbar-meta">共 {item?.seats.length ?? 0} 条席位记录</span><div className="gw-toolbar-spacer" /></div>
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>成员</th><th>邮箱</th><th>项目</th><th>状态</th><th>绑定时间</th><th>操作</th></tr></thead>
            <tbody>
              {(item?.seats ?? []).map(seat => (
                <tr key={seat.id} className={seat.status !== 'active' ? 'is-muted' : ''}>
                  <td>{seat.display_name}</td>
                  <td>{seat.email}</td>
                  <td>{seat.project_id || '—'}</td>
                  <td><span className={`gw-status-badge${seat.status === 'active' ? '' : ' is-warning'}`}>{seatStatusLabels[seat.status] ?? seat.status}</span></td>
                  <td>{formatDateTime(seat.bound_at)}</td>
                  <td>
                    {isOrgAdmin && seat.status === 'active' && (
                      <button className="gw-button gw-button-ghost" type="button" disabled={busy} onClick={() => release(seat)}>释放席位</button>
                    )}
                  </td>
                </tr>
              ))}
              {!item?.seats.length && (
                <tr><td colSpan={6} className="gw-empty">暂无席位记录{total === 0 ? '，组织尚无生效中的订阅' : ''}</td></tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
