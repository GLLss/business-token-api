import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button, DataPanel, Drawer, EmptyState, ErrorState, Icon, LoadingRows, PageHeader,
  MiniStats, SearchInput, Select, StatusTag, TableShell, exportCSV, formatDateTime, formatRelative,
  roleLabel, useOpsRequest, useToast
} from './components';
import type { ItemsResponse, OpsUser } from './types';

type SortKey = 'display_name' | 'role' | 'status' | 'last_active_at';

const roleOptions = [
  { value: 'ops_super_admin', label: '超级管理员' },
  { value: 'ops_admin', label: '管理员' },
  { value: 'ops_finance_admin', label: '财务运营' }
];

const permissionRows = [
  { module: '运营概览', super: '查看全部', admin: '业务待办', finance: '财务待办' },
  { module: '模型管理', super: '读写', admin: '读写', finance: '不可见' },
  { module: '组织机构', super: '读写', admin: '读写', finance: '只读' },
  { module: '用户管理', super: '全部', admin: '查看/状态', finance: '不可见' },
  { module: '价格与账务', super: '全部', admin: '提交/查看', finance: '审批/处置' },
  { module: '审计日志', super: '全部', admin: '查看/导出', finance: '查看' }
];

export default function OpsSystemUsersPage({ token, currentRole, currentUserID, currentUserType }: { token: string; currentRole: string; currentUserID: number; currentUserType?: 'internal' | 'external' }) {
  const notify = useToast();
  const users = useOpsRequest<ItemsResponse<OpsUser>>('/api/ops/internal-users', token);
  const [search, setSearch] = useState('');
  const [role, setRole] = useState('');
  const [status, setStatus] = useState('');
  const [sortKey, setSortKey] = useState<SortKey>('role');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const [saving, setSaving] = useState(false);
  const [roleUser, setRoleUser] = useState<OpsUser | null>(null);
  const [newRole, setNewRole] = useState('');
  const canManageRoles = currentRole === 'ops_super_admin';
  const systemUsers = users.data?.items ?? [];
  const activeSystemUsers = systemUsers.filter(item => item.status === 'active').length;
  const adminSystemUsers = systemUsers.filter(item => item.role === 'ops_admin').length;
  const superAdminSystemUsers = systemUsers.filter(item => item.role === 'ops_super_admin').length;

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    const result = (users.data?.items ?? []).filter(item => {
      const queryMatch = !query || [item.display_name, item.email, item.organization, item.department].some(value => value.toLowerCase().includes(query));
      return queryMatch && (!role || item.role === role) && (!status || item.status === status);
    });
    return result.sort((left, right) => {
      const a = String(left[sortKey] ?? '');
      const b = String(right[sortKey] ?? '');
      return a.localeCompare(b, 'zh-CN') * (sortDirection === 'asc' ? 1 : -1);
    });
  }, [users.data, search, role, status, sortKey, sortDirection]);

  const toggleSort = (key: SortKey) => {
    if (sortKey === key) setSortDirection(current => current === 'asc' ? 'desc' : 'asc');
    else {
      setSortKey(key);
      setSortDirection('asc');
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
      notify({ tone: 'success', title: '系统用户角色已更新', message: `${roleUser.display_name} → ${roleLabel(newRole)}` });
      setRoleUser(null);
      await users.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '角色更新失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSaving(false);
    }
  };

  const exportUsers = () => {
    exportCSV('operation-system-users.csv', ['姓名', '邮箱', '角色', '状态', '最近活跃'], filtered.map(item => [
      item.display_name, item.email, roleLabel(item.role), item.status, item.last_active_at ?? ''
    ]));
    notify({ tone: 'success', title: '系统用户清单已导出', message: `${filtered.length} 个账号` });
  };

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="系统用户管理"
        description="管理后台账号、角色权限、访问范围与安全认证状态。"
        actions={<>
          <Button compact onClick={exportUsers}><Icon name="download" size={14} />导出</Button>
          <Button compact onClick={() => { void users.reload(); notify({ tone: 'neutral', title: '系统用户数据已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <MiniStats items={[
        { icon: 'lock', value: systemUsers.length, label: '系统账号总数' },
        { icon: 'activity', value: activeSystemUsers, label: '正常账号' },
        { icon: 'users', value: adminSystemUsers, label: '运营管理员' },
        { icon: 'check', value: superAdminSystemUsers, label: '超级管理员' }
      ]} />

      <DataPanel>
        <div className="gw-toolbar">
          <div className="gw-toolbar-left">
            <SearchInput value={search} onChange={setSearch} placeholder="搜索姓名或邮箱" />
            <Select value={role} onChange={setRole} label="角色筛选">
              <option value="">全部角色</option>
              {roleOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
            </Select>
            <Select value={status} onChange={setStatus} label="状态筛选">
              <option value="">全部状态</option>
              <option value="active">正常</option>
              <option value="suspended">已停用</option>
            </Select>
          </div>
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">共 {filtered.length} 个账号</span>
        </div>

        {users.loading && !users.data ? <LoadingRows columns={7} /> : users.error ? <ErrorState message={users.error} onRetry={users.reload} /> : filtered.length === 0 ? <EmptyState title="没有匹配的系统用户" description="修改搜索词、角色或状态筛选。" /> : (
          <TableShell footer={<><span>显示 {filtered.length} / {users.data?.items.length ?? 0} 个系统账号</span><span>角色变更仅超级管理员可执行</span></>}>
            <table className="gw-table ops-table">
              <thead><tr>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('display_name')}>账号{sortKey === 'display_name' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('role')}>角色{sortKey === 'role' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('status')}>状态{sortKey === 'status' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th><button type="button" className="ops-sort-head" onClick={() => toggleSort('last_active_at')}>最近活跃{sortKey === 'last_active_at' && <Icon name={sortDirection === 'asc' ? 'arrowUp' : 'arrowDown'} size={11} />}</button></th>
                <th>创建时间</th>
                <th className="action-col">权限</th>
              </tr></thead>
              <tbody>{filtered.map(item => (
                <tr key={item.id}>
                  <td><div className="gw-cell-main"><span className="gw-avatar">{item.display_name.slice(0, 1)}</span><div><strong>{item.display_name}</strong><div className="gw-cell-sub">{item.email}</div></div></div></td>
                  <td><span className={`ops-role-tag ops-role-${item.role}`}><i />{roleLabel(item.role)}</span></td>
                  <td><StatusTag status={item.status} label={item.status === 'active' ? '正常' : item.status === 'suspended' ? '已停用' : item.status} /></td>
                  <td className="muted">{formatRelative(item.last_active_at)}</td>
                  <td className="muted tabular">{formatDateTime(item.created_at)}</td>
                  <td><button type="button" className="gw-link-button" onClick={() => openPermissions(item)}>编辑权限</button></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </DataPanel>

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
                {roleOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
              </Select>
              <Button tone="primary" onClick={saveRole} disabled={saving || (roleUser.user_type === 'internal' && currentUserType === 'internal' && roleUser.id === currentUserID) || newRole === roleUser.role}>{saving ? '保存中…' : '保存角色'}</Button>
              {roleUser.user_type === 'internal' && currentUserType === 'internal' && roleUser.id === currentUserID && <p className="ops-inline-note"><Icon name="lock" size={13} />不能修改自己的角色。</p>}
            </div>
          ) : <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>只读权限视图</strong><p>角色分配由超级管理员统一管理。</p></div></div>}
        </div>}
      </Drawer>
    </div>
  );
}
