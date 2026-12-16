import { useState } from 'react';
import { Modal, useOpsRequest, useToast, formatDateTime } from '../../ops/components';
import { request } from '../../lib/api';
import type { ConsolePlanOverview, OrgMember } from '../types';

const tierLabels: Record<string, string> = { basic: '基础版', standard: '标准版', advanced: '高级版', flagship: '旗舰版' };
const memberStatusLabels: Record<string, string> = { active: '正常', pending: '待激活' };

export default function PlanManagementPage({ token, planType, label }: {
  token: string;
  planType: 'coding_plan' | 'token_plan';
  label: string;
}) {
  const notify = useToast();
  const overview = useOpsRequest<{ item: ConsolePlanOverview }>(`/api/console/plan?plan_type=${planType}`, token);
  const members = useOpsRequest<{ items: OrgMember[] }>('/api/governance/members', token);
  const item = overview.data?.item;
  const subscription = item?.subscription;

  const [showAdd, setShowAdd] = useState(false);
  const [phone, setPhone] = useState('');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [saving, setSaving] = useState(false);
  const [addError, setAddError] = useState('');

  const contact = () => notify({
    tone: 'neutral',
    title: '请联系商务开通',
    message: '席位增购与订阅续费由接入方商务流程处理，暂不支持自助操作。'
  });

  const allocated = item?.allocated_seats ?? 0;
  const total = item?.total_seats ?? 0;
  const percent = total > 0 ? Math.min(100, Math.round((allocated / total) * 100)) : 0;
  const seatsAvailable = Boolean(item && item.organization_id && item.is_org_admin && total > 0 && allocated < total);

  const openAdd = () => {
    setPhone('');
    setName('');
    setEmail('');
    setAddError('');
    setShowAdd(true);
  };

  const submitAdd = async () => {
    if (!item?.organization_id) return;
    if (!/^1\d{10}$/.test(phone.trim())) {
      setAddError('请输入 11 位手机号');
      return;
    }
    if (!name.trim()) {
      setAddError('请输入成员姓名');
      return;
    }
    setSaving(true);
    setAddError('');
    try {
      const seat = await request<{ item: { display_name: string } }>(`/api/organizations/${item.organization_id}/seats`, {
        method: 'POST',
        body: JSON.stringify({
          phone: phone.trim(),
          display_name: name.trim(),
          email: email.trim() || undefined,
          seat_type: planType
        })
      }, token);
      notify({
        tone: 'success',
        title: '成员已添加',
        message: `${seat.item.display_name} 已加入组织并获得 ${label} 席位${seat.item.display_name ? '' : ''}；未注册手机号在成员注册后自动关联。`
      });
      setShowAdd(false);
      await Promise.all([overview.reload(), members.reload()]);
    } catch (cause) {
      setAddError(cause instanceof Error ? cause.message : '添加失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="gw-page console-page user-plan-page">
      <div className="gw-user-grid">
        <article className="gw-plan-hero">
          <div className="gw-plan-eyebrow">{label}</div>
          <h2 className="gw-plan-title">
            {subscription ? subscription.name : '暂无订阅'}
            {subscription && <span className={`gw-status-badge${subscription.status === 'active' ? '' : ' is-warning'}`}>生效中</span>}
          </h2>
          <div className="gw-plan-meta">
            <div><div className="gw-plan-meta-label">有效期至</div><div className="gw-plan-meta-value">{subscription?.expires_at ? subscription.expires_at.slice(0, 10).replace(/-/g, '.') : '—'}</div></div>
            <div><div className="gw-plan-meta-label">套餐级别</div><div className="gw-plan-meta-value">{tierLabels[subscription?.tier ?? ''] ?? subscription?.tier ?? '—'}</div></div>
            <div><div className="gw-plan-meta-label">席位使用</div><div className="gw-plan-meta-value">{percent}%</div></div>
          </div>
        </article>
        <aside className="gw-seat-card">
          <div className="gw-seat-head">
            <div><div className="gw-seat-label">使用中 / 已购席位</div><div className="gw-seat-value">{allocated}<small> / {total}</small></div></div>
          </div>
          <div className="gw-seat-track" role="progressbar" aria-label={`${label} 席位使用率`} aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${percent}%` }} /></div>
          <div className="gw-quota-meta"><span>已分配 {allocated}</span><span>待分配 {Math.max(total - allocated, 0)}</span></div>
        </aside>
      </div>

      <div className="gw-data-panel">
        <div className="gw-toolbar">
          <span className="gw-toolbar-meta">共 {members.data?.items.length ?? 0} 个成员</span>
          <div className="gw-toolbar-spacer" />
          {seatsAvailable ? (
            <button className="gw-button gw-button-accent" type="button" onClick={openAdd}>添加成员</button>
          ) : (
            <button className="gw-button gw-button-accent" type="button" onClick={contact}>添加成员</button>
          )}
        </div>
        {seatsAvailable && <p className="gw-form-hint">剩余 {total - allocated} 个席位，添加成员后将自动完成席位分配；手机号未注册的成员会在注册后自动关联。</p>}
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>成员</th><th>手机号</th><th>邮箱</th><th>角色</th><th>加入时间</th><th>状态</th><th>操作</th></tr></thead>
            <tbody>
              {(members.data?.items ?? []).map(member => (
                <tr key={member.id}>
                  <td><div className="gw-cell-main"><span className="gw-avatar">{member.display_name.slice(0, 1)}</span><div><strong>{member.display_name}</strong></div></div></td>
                  <td>{member.phone || '—'}</td>
                  <td>{member.email || '—'}</td>
                  <td>{member.role === 'admin' ? '管理员' : '成员'}</td>
                  <td>{formatDateTime(member.created_at)}</td>
                  <td><span className={`gw-status-badge${member.status === 'active' ? '' : ' is-warning'}`}>{memberStatusLabels[member.status] ?? member.status}</span></td>
                  <td>
                    {seatsAvailable ? (
                      <button className="gw-link-button" type="button" onClick={openAdd}>席位分配</button>
                    ) : (
                      <button className="gw-link-button" type="button" onClick={contact}>席位分配</button>
                    )}
                  </td>
                </tr>
              ))}
              {(members.data?.items ?? []).length === 0 && <tr><td colSpan={7}><div style={{ padding: 18 }} className="plan-muted">暂无组织成员。</div></td></tr>}
            </tbody>
          </table>
        </div>
        <div className="gw-table-foot"><span>显示 1-{members.data?.items.length ?? 0} 条</span><span className="gw-page-size-note">每页 10 条</span></div>
      </div>

      <Modal
        open={showAdd}
        title="添加成员"
        description={`输入成员手机号、姓名与邮箱（选填），保存后立即分配 ${label} 席位。`}
        onClose={() => { if (!saving) setShowAdd(false); }}
        width={520}
        footer={(
          <>
            <button className="gw-button" type="button" onClick={() => setShowAdd(false)} disabled={saving}>取消</button>
            <button className="gw-button gw-button-accent" type="button" onClick={submitAdd} disabled={saving || !phone.trim() || !name.trim()}>
              {saving ? '保存中…' : '添加并分配席位'}
            </button>
          </>
        )}
      >
        <label className="gw-field">
          <span>手机号</span>
          <input className="gw-input" value={phone} onChange={event => setPhone(event.target.value.replace(/\D/g, ''))} maxLength={11} placeholder="11 位手机号" inputMode="numeric" autoFocus />
        </label>
        <label className="gw-field">
          <span>姓名</span>
          <input className="gw-input" value={name} onChange={event => setName(event.target.value)} maxLength={64} placeholder="企业内展示的姓名" />
        </label>
        <label className="gw-field">
          <span>邮箱（选填）</span>
          <input className="gw-input" type="email" value={email} onChange={event => setEmail(event.target.value)} maxLength={255} placeholder="仅在本企业内展示，可与注册邮箱不同" />
        </label>
        <p className="gw-form-hint">手机号是平台全局唯一标识；姓名与邮箱只在本企业内生效。成员尚未注册时，账号会以“待激活”状态预创建，注册后自动关联席位。</p>
        {addError && <p className="gw-form-error">{addError}</p>}
      </Modal>
    </div>
  );
}
