import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button,
  Checkbox,
  ConfirmDialog,
  Drawer,
  EmptyState,
  ErrorState,
  Icon,
  IconButton,
  LoadingRows,
  PageHeader,
  Panel,
  SearchInput,
  Select,
  StatusTag,
  TableShell,
  exportCSV,
  formatDateTime,
  formatRelative,
  roleLabel,
  useOpsRequest,
  useToast
} from './components';
import type { ItemsResponse, OpsUser } from './types';

type SortKey = 'display_name' | 'role' | 'organization' | 'status' | 'last_active_at';

const internalRoleOptions = [
  { value: 'ops_super_admin', label: '超级管理员' },
  { value: 'ops_admin', label: '管理员' },
  { value: 'ops_finance_admin', label: '财务运营' }
];
const externalRoleOptions = [{ value: 'user', label: '外部用户' }];

const permissionRows = [
  { module: '运营概览', super: '查看全部', admin: '业务待办', finance: '财务待办' },
  { module: '模型管理', super: '读写', admin: '读写', finance: '不可见' },
  { module: '组织机构', super: '读写', admin: '读写', finance: '只读' },
  { module: '用户管理', super: '全部', admin: '查看/状态', finance: '不可见' },
  { module: '价格与账务', super: '全部', admin: '提交/查看', finance: '审批/处置' },
  { module: '审计日志', super: '全部', admin: '查看/导出', finance: '查看' }
];

export default function OpsUsersPage({ token, currentRole, currentUserID, currentUserType }: { token: string; currentRole: string; currentUserID: number; currentUserType?: 'internal' | 'external' }) {
  const notify = useToast();
  const externalUsers = useOpsRequest<ItemsResponse<OpsUser>>('/api/ops/users', token);
  const internalUsers = useOpsRequest<ItemsResponse<OpsUser>>('/api/ops/internal-users', token);
  const [activeKind, setActiveKind] = useState<'external' | 'internal'>('external');
  const [search, setSearch] = useState('');
  const [role, setRole] = useState('');
  const [status, setStatus] = useState('');
  const [sortKey, setSortKey] = useState<SortKey>('role');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [pendingStatus, setPendingStatus] = useState<'active' | 'suspended' | null>(null);
  const [saving, setSaving] = useState(false);
  const [roleUser, setRoleUser] = useState<OpsUser | null>(null);
  const [newRole, setNewRole] = useState('');
  const canManageRoles = currentRole === 'ops_super_admin' && activeKind === 'internal';
  const activeUsers = activeKind === 'internal' ? internalUsers : externalUsers;
  const isSelectable = (user: OpsUser) => activeKind === 'external';

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    const result = (activeUsers.data?.items ?? []).filter(item => {
      const queryMatch = !query || [item.display_name, item.email, item.organization, item.department].some(value => value.toLowerCase().includes(query));
      return queryMatch && (!role || item.role === role) && (!status || item.status === status);
    });
    return result.sort((left, right) => {
      const a = String(left[sortKey] ?? '');
      const b = String(right[sortKey] ?? '');
      return a.localeCompare(b, 'zh-CN') * (sortDirection === 'asc' ? 1 : -1);
    });
  }, [activeUsers.data, search, role, status, sortKey, sortDirection]);

  const switchKind = (kind: 'external' | 'internal') => {
    setActiveKind(kind);
    setRole('');
    setStatus('');
    setSelected(new Set());
  };

  const toggleSort = (key: SortKey) => {
    if (sortKey === key) setSortDirection(current => current === 'asc' ? 'desc' : 'asc');
    else {
      setSortKey(key);
      setSortDirection('asc');
    }
  };
  const toggleOne = (id: number, checked: boolean) => setSelected(current => {
    const next = new Set(current);
    if (checked) next.add(id);
    else next.delete(id);
    return next;
  });
  const selectable = filtered.filter(isSelectable);
  const allSelected = selectable.length > 0 && selectable.every(item => selected.has(item.id));
  const someSelected = selectable.some(item => selected.has(item.id));
  const toggleAll = (checked: boolean) => setSelected(checked ? new Set(selectable.map(item => item.id)) : new Set());

  const updateBulkStatus = async () => {
    if (!pendingStatus) return;
    setSaving(true);
    try {
      const result = await request<{ changed: number }>('/api/ops/users/bulk-status', {
        method: 'POST',
        body: JSON.stringify({ user_ids: [...selected], status: pendingStatus })
      }, token);
      notify({
        tone: 'success',
        title: pendingStatus === 'suspended' ? '用户已批量停用' : '用户已批量启用',
        message: `${result.changed} 个账号已更新`
      });
      setPendingStatus(null);
      setSelected(new Set());
      await activeUsers.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '批量操作失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSaving(false);
    }
  };

  const openPermissions = (user: OpsUser) => {
    setRoleUser(user);
    setNewRole(user.role);
  };
  const saveRole = async () => {
    if (!roleUser || !newRole || newRole === roleUser.role) return;
    setSaving(true);
    try {
      await request(`/api/ops/internal-users/${roleUser.id}/role`, {
        method: 'PATCH',
        body: JSON.stringify({ role: newRole })
      }, token);
      notify({ tone: 'success', title: '角色权限已更新', message: `${roleUser.display_name} → ${roleLabel(newRole)}` });
      setRoleUser(null);
      await activeUsers.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '角色更新失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSaving(false);
    }
  };
  const exportUsers = () => {
    exportCSV('operation-users.csv', ['姓名', '邮箱', '角色', '组织', '部门', '状态', '最近活跃'], filtered.map(item => [
      item.display_name, item.email, roleLabel(item.role), item.organization, item.department, item.status, item.last_active_at ?? ''
    ]));
    notify({ tone: 'success', title: '用户清单已导出', message: `${filtered.length} 个账号` });
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="用户与权限"
        description="内部运营人员与外部客户用户分开管理。"
        meta={<span className="ops-count-badge tabular">{activeUsers.data?.items.length ?? 0} 个{activeKind === 'internal' ? '内部' : '外部'}账号</span>}
        actions={<>
          <Button compact onClick={exportUsers}><Icon name="download" size={14} />导出</Button>
          <Button compact tone="primary" onClick={() => { void activeUsers.reload(); notify({ tone: 'neutral', title: '用户数据已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <div className="ops-tabs" role="tablist" aria-label="用户类型">
        <button type="button" role="tab" aria-selected={activeKind === 'external'} className={activeKind === 'external' ? 'active' : ''} onClick={() => switchKind('external')}>外部用户</button>
        <button type="button" role="tab" aria-selected={activeKind === 'internal'} className={activeKind === 'internal' ? 'active' : ''} onClick={() => switchKind('internal')}>内部用户</button>
      </div>

      <Panel className="ops-work-panel">
        <div className="ops-table-toolbar">
          <div className="ops-toolbar-left">
            <SearchInput value={search} onChange={setSearch} placeholder="搜索姓名、邮箱或组织" />
            <Select value={role} onChange={setRole} label="角色筛选">
              <option value="">全部角色</option>
              {(activeKind === 'internal' ? internalRoleOptions : externalRoleOptions).map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
            </Select>
            <Select value={status} onChange={setStatus} label="状态筛选">
              <option value="">全部状态</option>
              <option value="active">正常</option>
              <option value="suspended">已停用</option>
            </Select>
          </div>
          <div className="ops-toolbar-right"><span>{filtered.length} 个结果</span><IconButton label="更多筛选"><Icon name="filter" size={15} /></IconButton></div>
        </div>

        {selected.size > 0 && (
          <div className="ops-batch-bar">
            <span><strong className="tabular">{selected.size}</strong> 个账号已选择</span>
            <div>
              <Button compact onClick={() => setPendingStatus('active')}><Icon name="check" size={13} />批量启用</Button>
              <Button compact tone="danger" onClick={() => setPendingStatus('suspended')}><Icon name="lock" size={13} />批量停用</Button>
              <button type="button" className="ops-text-button" onClick={() => setSelected(new Set())}>取消选择</button>
            </div>
          </div>
        )}

        {activeUsers.loading && !activeUsers.data ? <LoadingRows columns={8} /> : activeUsers.error ? <ErrorState message={activeUsers.error} onRetry={activeUsers.reload} /> : filtered.length === 0 ? <EmptyState title="没有匹配的用户" description="修改搜索词、角色或状态筛选。" /> : (
          <TableShell footer={<><span>显示 {filtered.length} / {activeUsers.data?.items.length ?? 0} 个{activeKind === 'internal' ? '内部' : '外部'}账号</span><span>角色变更仅超级管理员可执行</span></>}>
            <table className="ops-table">
              <thead><tr>
                <th className="checkbox-col"><Checkbox checked={allSelected} indeterminate={!allSelected && someSelected} onChange={toggleAll} label="选择全部用户" /></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('display_name')}>用户{sortKey === 'display_name' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('role')}>角色{sortKey === 'role' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('organization')}>组织 / 部门{sortKey === 'organization' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('status')}>状态{sortKey === 'status' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('last_active_at')}>最近活跃{sortKey === 'last_active_at' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th>创建时间</th>
                <th className="action-col">权限</th>
              </tr></thead>
              <tbody>{filtered.map(item => (
                <tr key={item.id} className={selected.has(item.id) ? 'selected' : ''}>
                  <td className="checkbox-col"><Checkbox checked={selected.has(item.id)} disabled={!isSelectable(item)} onChange={checked => toggleOne(item.id, checked)} label={isSelectable(item) ? `选择 ${item.display_name}` : `${item.display_name} 仅超级管理员可批量操作`} /></td>
                  <td><div className="ops-person-cell"><span className={`ops-avatar ${item.role.startsWith('ops_') ? 'ops-avatar-platform' : ''}`}>{item.display_name.slice(0, 1)}</span><div><strong>{item.display_name}</strong><span>{item.email}</span></div></div></td>
                  <td><span className={`ops-role-tag ops-role-${item.role}`}><i />{roleLabel(item.role)}</span></td>
                  <td><div className="ops-stacked-cell"><strong>{item.organization}</strong><span>{item.department}</span></div></td>
                  <td><StatusTag status={item.status} label={item.status === 'active' ? '正常' : item.status === 'suspended' ? '已停用' : item.status} /></td>
                  <td className="muted">{formatRelative(item.last_active_at)}</td>
                  <td className="muted tabular">{formatDateTime(item.created_at)}</td>
                  <td className="action-col"><button type="button" className="ops-row-action" onClick={() => openPermissions(item)}>查看权限<Icon name="chevronRight" size={12} /></button></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </Panel>

      <ConfirmDialog
        open={Boolean(pendingStatus)}
        title={pendingStatus === 'suspended' ? '批量停用账号' : '批量启用账号'}
        description={pendingStatus === 'suspended' ? '停用后账号会话将失效，用户无法继续登录控制台。' : '启用后用户可重新登录并恢复原有权限。'}
        confirmLabel={pendingStatus === 'suspended' ? '确认停用' : '确认启用'}
        tone={pendingStatus === 'suspended' ? 'danger' : 'primary'}
        busy={saving}
        onConfirm={updateBulkStatus}
        onClose={() => setPendingStatus(null)}
      >
        <div className="ops-impact-box"><span>影响账号</span><strong className="tabular">{selected.size} 个</strong><p>当前登录中的运营账号不会被自己停用。</p></div>
      </ConfirmDialog>

      <Drawer open={Boolean(roleUser)} title="角色与权限" subtitle={roleUser ? `${roleUser.display_name} · ${roleUser.email}` : ''} onClose={() => setRoleUser(null)}>
        {roleUser && <div className="ops-detail-stack">
          <div className="ops-permission-current">
            <span>当前角色</span>
            <strong><i className={`ops-role-dot ops-role-${roleUser.role}`} />{roleLabel(roleUser.role)}</strong>
          </div>
          <div className="ops-permission-matrix">
            <div className="ops-permission-head"><span>模块</span><span>超级管理员</span><span>管理员</span><span>财务运营</span></div>
            {permissionRows.map(row => <div key={row.module}><strong>{row.module}</strong><span>{row.super}</span><span>{row.admin}</span><span>{row.finance}</span></div>)}
          </div>
          {canManageRoles ? (
            <div className="ops-role-editor">
              <label htmlFor="ops-role-select">分配角色</label>
              <Select value={newRole} onChange={setNewRole} label="分配角色">
                {(activeKind === 'internal' ? internalRoleOptions : externalRoleOptions).map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
              </Select>
              <Button tone="primary" onClick={saveRole} disabled={saving || roleUser.user_type === 'internal' && currentUserType === 'internal' && roleUser.id === currentUserID || newRole === roleUser.role}>{saving ? '保存中…' : '保存角色'}</Button>
              {roleUser.user_type === 'internal' && currentUserType === 'internal' && roleUser.id === currentUserID && <p className="ops-inline-note"><Icon name="lock" size={13} />不能修改自己的角色。</p>}
            </div>
          ) : <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>只读权限视图</strong><p>角色分配由超级管理员统一管理。</p></div></div>}
        </div>}
      </Drawer>
    </div>
  );
}
