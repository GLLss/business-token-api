import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Button,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  Modal,
  PageHeader,
  Panel,
  SearchInput,
  StatusTag,
  TableShell,
  useOpsRequest,
  useToast
} from './components';
import { request } from '../lib/api';
import type { ItemsResponse, OpsOrganization } from './types';

export default function OpsOrganizationsPage({ token }: { token: string }) {
  const notify = useToast();
  const navigate = useNavigate();
  const organizations = useOpsRequest<ItemsResponse<OpsOrganization>>('/api/ops/organizations', token);
  const [selectedID, setSelectedID] = useState<number | null>(null);
  const [organizationSearch, setOrganizationSearch] = useState('');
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

  const items = useMemo(() => organizations.data?.items ?? [], [organizations.data]);
  const selected = useMemo(() => items.find(item => item.id === selectedID) ?? null, [items, selectedID]);
  const filteredOrganizations = useMemo(() => {
    const query = organizationSearch.trim().toLowerCase();
    if (!query) return items;
    return items.filter(item => [item.name, item.code, item.admin_email, item.contract_no].some(value => value.toLowerCase().includes(query)));
  }, [items, organizationSearch]);

  const createOrganization = async () => {
    if (!newCode.trim() || !newName.trim()) {
      notify({ tone: 'neutral', title: '请完善客户信息', message: '客户编码和名称都是必填项。' });
      return;
    }
    setCreating(true);
    try {
      await request('/api/ops/organizations', {
        method: 'POST',
        body: JSON.stringify({
          code: newCode.trim(), name: newName.trim(),
          timezone: newTimezone.trim() || 'Asia/Shanghai', admin_email: adminEmail.trim()
        })
      }, token);
      notify({ tone: 'success', title: '客户已创建', message: `${newName} 已接入专线客户列表。` });
      setShowCreate(false); setNewCode(''); setNewName(''); setAdminEmail('');
      await organizations.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '创建客户失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setCreating(false);
    }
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
        description="管理通过专线接入的B端客户。"
        meta={<span className="ops-count-badge tabular">{items.length} 个客户</span>}
        actions={<>
          <Button compact onClick={() => void organizations.reload()}><Icon name="refresh" size={14} />刷新</Button>
          <Button compact tone="primary" onClick={() => setShowCreate(current => !current)}><Icon name="plus" size={14} />新建客户</Button>
          {selected && <Button compact onClick={() => setShowSignPlan(true)}><Icon name="plus" size={14} />签约套餐</Button>}
        </>}
      />

      <Panel title="客户列表" description="企业客户、合同与接入状态。成员请通过每行的用户管理入口查看。"
        actions={<SearchInput value={organizationSearch} onChange={setOrganizationSearch} placeholder="搜索客户、编码或管理员" />}>
        {organizations.loading && !organizations.data ? <LoadingRows columns={7} rows={8} /> : organizations.error ? <ErrorState message={organizations.error} onRetry={organizations.reload} /> : filteredOrganizations.length === 0 ? <EmptyState title="没有匹配的客户" description="调整客户搜索条件。" /> : (
          <TableShell footer={<><span>{filteredOrganizations.length} 个客户</span><span>点击行选中客户，签约套餐与用户管理在行内操作</span></>}>
            <table className="ops-table ops-compact-table">
              <thead><tr>
                <th>客户</th><th className="numeric">用户</th><th>接入区域</th><th>合同</th>
                <th className="numeric">剩余额度</th><th>状态</th><th className="action-col">操作</th>
              </tr></thead>
              <tbody>{filteredOrganizations.map(item => (
                <tr key={item.id} className={selectedID === item.id ? 'selected' : ''} onClick={() => setSelectedID(item.id)}>
                  <td><div className="ops-person-cell"><span className="ops-avatar"><Icon name="organizations" size={13} /></span><div><strong>{item.name}</strong><span>{item.code}</span></div></div></td>
                  <td className="numeric tabular">{item.member_count}</td>
                  <td>{item.access_region}</td>
                  <td className="ops-code">{item.contract_no || <span className="muted">未签约</span>}</td>
                  <td className="numeric tabular">{(item.remaining_micro_credits / 1_000_000).toLocaleString()}</td>
                  <td><StatusTag status={item.status === 'active' ? 'success' : 'danger'} label={item.status === 'active' ? '正常' : item.status} /></td>
                  <td className="action-col"><div className="ops-row-actions">
                    <button
                      type="button"
                      className="ops-row-action"
                      onClick={event => { event.stopPropagation(); navigate(`/ops/users?org=${encodeURIComponent(item.name)}`); }}
                    >用户管理</button>
                    <button
                      type="button"
                      className="ops-row-action"
                      onClick={event => { event.stopPropagation(); setSelectedID(item.id); setShowSignPlan(true); }}
                    >签约</button>
                  </div></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </Panel>

      {showCreate && (
        <Panel title="新建客户" description="创建B端客户组织并指定初始管理员。">
          <form className="ops-inline-form" onSubmit={event => { event.preventDefault(); void createOrganization(); }}>
            <input value={newCode} onChange={event => setNewCode(event.target.value)} placeholder="客户编码，如 acme" required />
            <input value={newName} onChange={event => setNewName(event.target.value)} placeholder="客户名称" required />
            <input value={newTimezone} onChange={event => setNewTimezone(event.target.value)} placeholder="Asia/Shanghai" />
            <input value={adminEmail} onChange={event => setAdminEmail(event.target.value)} type="email" placeholder="管理员邮箱（已有用户）" required />
            <Button type="submit" compact tone="primary" disabled={creating}>创建</Button>
          </form>
        </Panel>
      )}

      <Modal
        open={showSignPlan}
        title="签约套餐"
        description="为当前选中客户绑定已发布的套餐版本，绑定后网关按套餐限流与模型范围执行。"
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
