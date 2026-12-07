import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Button,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  PageHeader,
  Panel,
  ProgressBar,
  SearchInput,
  StatusTag,
  TableShell,
  exportCSV,
  formatDateTime,
  formatRelative,
  useOpsRequest,
  useToast
} from './components';
import { request } from '../lib/api';
import { Modal } from './components';
import type { ItemsResponse, OpsOrganization, OpsOrganizationMember } from './types';

export default function OpsOrganizationsPage({ token }: { token: string }) {
  const notify = useToast();
  const navigate = useNavigate();
  const organizations = useOpsRequest<ItemsResponse<OpsOrganization>>('/api/ops/organizations', token);
  const [selectedID, setSelectedID] = useState<number | null>(null);
  const [organizationSearch, setOrganizationSearch] = useState('');
  const [memberSearch, setMemberSearch] = useState('');
  const [updating, setUpdating] = useState(false);
  const [showCreate, setShowCreate] = useState(false);
  const [creating, setCreating] = useState(false);
  const [newCode, setNewCode] = useState('');
  const [newName, setNewName] = useState('');
  const [newTimezone, setNewTimezone] = useState('Asia/Shanghai');
  const [adminEmail, setAdminEmail] = useState('');
  const [showSignPlan, setShowSignPlan] = useState(false);
  const [signPlanVersionID, setSignPlanVersionID] = useState('');
  const [signing, setSigning] = useState(false);
  const planVersions = useOpsRequest<ItemsResponse<{ id: number; plan_name: string; plan_code: string; version_no: number; billing_mode: string; status: string }>>(showSignPlan ? '/api/ops/plan-versions' : null, token);
  const [memberEmail, setMemberEmail] = useState('');
  const [adding, setAdding] = useState(false);

  const items = organizations.data?.items ?? [];
  const selected = useMemo(() => items.find(item => item.id === selectedID) ?? null, [items, selectedID]);
  const members = useOpsRequest<ItemsResponse<OpsOrganizationMember>>(selectedID ? `/api/ops/organizations/${selectedID}/members` : null, token);

  useEffect(() => {
    if (selectedID === null && items.length) setSelectedID(items[0].id);
  }, [items, selectedID]);

  const filteredOrganizations = useMemo(() => {
    const query = organizationSearch.trim().toLowerCase();
    if (!query) return items;
    return items.filter(item => [item.name, item.code, item.admin_email, item.access_region]
      .some(value => value.toLowerCase().includes(query)));
  }, [items, organizationSearch]);

  const filteredMembers = useMemo(() => {
    const query = memberSearch.trim().toLowerCase();
    if (!query) return members.data?.items ?? [];
    return (members.data?.items ?? []).filter(item => [item.display_name, item.email, item.role]
      .some(value => value.toLowerCase().includes(query)));
  }, [members.data, memberSearch]);

  const setAdmin = async (userID: number) => {
    if (!selectedID || updating) return;
    setUpdating(true);
    try {
      await request(`/api/ops/organizations/${selectedID}/members/${userID}/role`, {
        method: 'PATCH',
        body: JSON.stringify({ role: 'admin' })
      }, token);
      notify({ tone: 'success', title: '管理员已更新', message: '该客户的其他成员已自动调整为普通成员。' });
      await Promise.all([organizations.reload(), members.reload()]);
    } catch (cause) {
      notify({ tone: 'danger', title: '更新失败', message: cause instanceof Error ? cause.message : '请稍后重试。' });
    } finally {
      setUpdating(false);
    }
  };

  const createOrganization = async () => {
    if (creating) return;
    setCreating(true);
    try {
      const result = await request<{ item: OpsOrganization }>('/api/ops/organizations', {
        method: 'POST',
        body: JSON.stringify({ code: newCode, name: newName, timezone: newTimezone, admin_email: adminEmail })
      }, token);
      setSelectedID(result.item.id);
      setShowCreate(false); setNewCode(''); setNewName(''); setAdminEmail('');
      await organizations.reload();
      notify({ tone: 'success', title: 'B端客户已创建', message: result.item.name });
    } catch (cause) {
      notify({ tone: 'danger', title: '创建失败', message: cause instanceof Error ? cause.message : '请稍后重试。' });
    } finally {
      setCreating(false);
    }
  };

  const addMember = async () => {
    if (!selectedID || adding) return;
    setAdding(true);
    try {
      await request(`/api/ops/organizations/${selectedID}/members`, {
        method: 'POST',
        body: JSON.stringify({ email: memberEmail, role: 'member' })
      }, token);
      setMemberEmail('');
      await Promise.all([organizations.reload(), members.reload()]);
      notify({ tone: 'success', title: '成员已加入', message: '真实用户已加入该B端客户。' });
    } catch (cause) {
      notify({ tone: 'danger', title: '加入失败', message: cause instanceof Error ? cause.message : '请稍后重试。' });
    } finally {
      setAdding(false);
    }
  };

  const exportMembers = () => {
    exportCSV('b2b-organization-members.csv', ['姓名', '邮箱', '客户', '角色', '状态', '最近活跃'], filteredMembers.map(item => [
      item.display_name, item.email, selected?.name ?? '', item.role, item.status, item.last_active_at ?? ''
    ]));
    notify({ tone: 'success', title: '成员清单已导出', message: `${filteredMembers.length} 位真实用户` });
  };

  const signPlan = async () => {
    if (!selected || !signPlanVersionID) return;
    setSigning(true);
    try {
      await request(`/api/ops/organizations/${selected.id}/contract`, {
        method: 'POST',
        body: JSON.stringify({ plan_version_id: Number(signPlanVersionID) })
      }, token);
      notify({ tone: 'success', title: '套餐签约成功', message: `${selected.name} 已绑定所选套餐版本。` });
      setShowSignPlan(false);
      setSignPlanVersionID('');
      await organizations.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '签约失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSigning(false);
    }
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="客户管理"
        description="管理通过专线接入的B端客户及其真实用户。"
        meta={<span className="ops-count-badge tabular">{items.length} 个客户</span>}
        actions={<>
          <Button compact onClick={() => { void organizations.reload(); if (selectedID) void members.reload(); }}><Icon name="refresh" size={14} />刷新</Button>
          <Button compact tone="primary" onClick={() => setShowCreate(current => !current)}><Icon name="plus" size={14} />新建客户</Button>
          {selected && <Button compact onClick={() => setShowSignPlan(true)}><Icon name="plus" size={14} />签约套餐</Button>}
          <Button compact onClick={exportMembers} disabled={!selected}><Icon name="download" size={14} />导出成员</Button>
        </>}
      />

      <div className="ops-organization-layout">
        <Panel className="ops-tree-panel" title="客户列表" description="企业客户及其专线接入状态">
          <div className="ops-tree-search"><SearchInput value={organizationSearch} onChange={setOrganizationSearch} placeholder="搜索客户、编码或管理员" /></div>
          <div className="ops-tree" role="list" aria-label="B端客户列表">
            {organizations.loading && !organizations.data ? <LoadingRows columns={2} rows={7} /> : organizations.error ? <ErrorState message={organizations.error} onRetry={organizations.reload} /> : filteredOrganizations.length === 0 ? <EmptyState title="没有匹配的客户" description="调整客户搜索条件。" /> : filteredOrganizations.map(item => (
              <button
                key={item.id}
                type="button"
                role="listitem"
                className={`ops-tree-row${selectedID === item.id ? ' selected' : ''}`}
                onClick={() => setSelectedID(item.id)}
              >
                <span className="ops-tree-folder"><Icon name="organizations" size={14} /></span>
                <div>
                  <strong>{item.name}</strong>
                  <span>{item.code} · {item.member_count} 位用户 · {item.access_region}</span>
                </div>
                <span
                  role="link"
                  aria-label={`查看 ${item.name} 的用户`}
                  className="ops-tree-action"
                  onClick={event => {
                    event.stopPropagation();
                    navigate(`/ops/users?org=${encodeURIComponent(item.name)}`);
                  }}
                ><Icon name="users" size={13} />用户管理</span>
              </button>
            ))}
          </div>
          {showCreate && (
            <form className="ops-inline-form" onSubmit={event => { event.preventDefault(); void createOrganization(); }}>
              <input value={newCode} onChange={event => setNewCode(event.target.value)} placeholder="客户编码" required minLength={2} maxLength={64} />
              <input value={newName} onChange={event => setNewName(event.target.value)} placeholder="公司名称" required maxLength={128} />
              <input value={newTimezone} onChange={event => setNewTimezone(event.target.value)} placeholder="时区" maxLength={64} />
              <input value={adminEmail} onChange={event => setAdminEmail(event.target.value)} type="email" placeholder="管理员邮箱（已有用户）" required />
              <Button type="submit" compact tone="primary" disabled={creating}>创建</Button>
            </form>
          )}
          <footer className="ops-tree-footer"><span>组织代表企业客户，不是内部部门。</span></footer>
        </Panel>

        <Panel
          className="ops-member-panel"
          title={selected?.name ?? '组织成员'}
          description={selected ? `${selected.code} · ${selected.contract_no || '未签约'} · 管理员 ${selected.admin_email || '未设置'}` : '选择一个B端客户'}
          actions={<SearchInput value={memberSearch} onChange={setMemberSearch} placeholder="搜索真实用户" />}
        >
          {selected && (
            <form className="ops-inline-form" onSubmit={event => { event.preventDefault(); void addMember(); }}>
              <input value={memberEmail} onChange={event => setMemberEmail(event.target.value)} type="email" placeholder="添加已有真实用户邮箱" required />
              <Button type="submit" compact tone="primary" disabled={adding}>加入客户</Button>
            </form>
          )}
          {!selected ? <EmptyState title="请选择B端客户" description="左侧列表选择企业客户后查看其真实用户。" /> : members.loading && !members.data ? <LoadingRows columns={6} /> : members.error ? <ErrorState message={members.error} onRetry={members.reload} /> : filteredMembers.length === 0 ? <EmptyState title="该客户暂无成员" description="将真实用户加入该客户组织后会显示在这里。" /> : (
            <TableShell footer={<><span>{filteredMembers.length} 位真实用户</span><span>每个客户可设置一位管理员</span></>}>
              <table className="ops-table">
                <thead><tr><th>用户</th><th>角色</th><th>状态</th><th>最近活跃</th><th>加入时间</th><th>操作</th></tr></thead>
                <tbody>{filteredMembers.map(item => (
                  <tr key={item.user_id}>
                    <td><div className="ops-person-cell"><span className="ops-avatar">{item.display_name.slice(0, 1)}</span><div><strong>{item.display_name}</strong><span>{item.email}</span></div></div></td>
                    <td><StatusTag status={item.role === 'admin' ? 'active' : 'neutral'} label={item.role === 'admin' ? '管理员' : '成员'} /></td>
                    <td><StatusTag status={item.status} label={item.status === 'active' ? '启用' : item.status === 'suspended' ? '停用' : item.status} /></td>
                    <td className="muted">{formatRelative(item.last_active_at)}</td>
                    <td className="muted">{formatDateTime(item.created_at)}</td>
                    <td>{item.role === 'admin' ? <span className="muted">当前管理员</span> : <Button compact tone="primary" disabled={updating} onClick={() => void setAdmin(item.user_id)}>设为管理员</Button>}</td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      </div>

      {selected && (
        <Panel className="ops-detail-panel" title="客户上下文" description="专线接入、合同与客户额度信息。">
          <div className="ops-detail-grid">
            <div><span>客户编码</span><strong>{selected.code}</strong></div>
            <div><span>专线区域</span><strong>{selected.access_region}</strong></div>
            <div><span>合同</span><strong>{selected.contract_no || '未签约'}</strong></div>
            <div><span>计费模式</span><strong>{selected.billing_mode || '未配置'}</strong></div>
            <div><span>剩余额度</span><strong className="tabular">{(selected.remaining_micro_credits / 1_000_000).toLocaleString()} credits</strong></div>
            <div><span>客户健康</span><div className="ops-health-cell"><ProgressBar value={selected.health_score} tone={selected.health_score < 60 ? 'danger' : selected.health_score < 80 ? 'warning' : 'success'} /><span className="tabular">{selected.health_score}</span></div></div>
          </div>
        </Panel>
      )}

      <Modal
        open={showSignPlan}
        title="签约套餐"
        description="为当前客户绑定已发布的套餐版本，绑定后网关按套餐限流与模型范围执行。"
        onClose={() => setShowSignPlan(false)}
        footer={<>
          <Button compact onClick={() => setShowSignPlan(false)} disabled={signing}>取消</Button>
          <Button compact tone="primary" disabled={signing || !signPlanVersionID} onClick={signPlan}>确认签约</Button>
        </>}
      >
        <label className="ops-field"><span>选择已发布套餐版本</span>
          <select value={signPlanVersionID} onChange={event => setSignPlanVersionID(event.target.value)}>
            <option value="">选择套餐版本</option>
            {(planVersions.data?.items ?? []).filter(item => item.status === 'active').map(item => (
              <option key={item.id} value={item.id}>{item.plan_name} · v{item.version_no} · {item.billing_mode}</option>
            ))}
          </select>
        </label>
        {selected && <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>签约对象</strong><p>{selected.name} · {selected.code} · 现合同 {selected.contract_no || '未签约'}</p></div></div>}
      </Modal>
    </div>
  );
}
