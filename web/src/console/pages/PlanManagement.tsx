import { useOpsRequest, useToast, formatDateTime } from '../../ops/components';
import type { ConsolePlanOverview, OrgMember } from '../types';

const tierLabels: Record<string, string> = { basic: '基础版', standard: '标准版', advanced: '高级版', flagship: '旗舰版' };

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

  const contact = () => notify({
    tone: 'neutral',
    title: '请联系商务开通',
    message: '席位增购与订阅续费由接入方商务流程处理，暂不支持自助操作。'
  });

  const allocated = item?.allocated_seats ?? 0;
  const total = item?.total_seats ?? 0;
  const percent = total > 0 ? Math.min(100, Math.round((allocated / total) * 100)) : 0;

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
          <button className="gw-button gw-button-accent" type="button" onClick={contact}>添加成员</button>
        </div>
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>成员</th><th>邮箱</th><th>角色</th><th>加入时间</th><th>状态</th><th>操作</th></tr></thead>
            <tbody>
              {(members.data?.items ?? []).map(member => (
                <tr key={member.id}>
                  <td><div className="gw-cell-main"><span className="gw-avatar">{member.display_name.slice(0, 1)}</span><div><strong>{member.display_name}</strong></div></div></td>
                  <td>{member.email}</td>
                  <td>{member.role === 'admin' ? '管理员' : '成员'}</td>
                  <td>{formatDateTime(member.created_at)}</td>
                  <td><span className={`gw-status-badge${member.status === 'active' ? '' : ' is-warning'}`}>{member.status === 'active' ? '正常' : member.status}</span></td>
                  <td><button className="gw-link-button" type="button" onClick={contact}>席位分配</button></td>
                </tr>
              ))}
              {(members.data?.items ?? []).length === 0 && <tr><td colSpan={6}><div style={{ padding: 18 }} className="plan-muted">暂无组织成员。</div></td></tr>}
            </tbody>
          </table>
        </div>
        <div className="gw-table-foot"><span>显示 1-{members.data?.items.length ?? 0} 条</span><span className="gw-page-size-note">每页 10 条</span></div>
      </div>
    </div>
  );
}
