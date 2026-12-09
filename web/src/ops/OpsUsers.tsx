import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { request } from '../lib/api';
import {
  Button,
  Checkbox,
  ConfirmDialog,
  DataPanel,
  Drawer,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  MiniStats,
  PageHeader,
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

const externalRoleOptions = [{ value: 'user', label: '外部用户' }];

export default function OpsUsersPage({ token }: { token: string }) {
  const notify = useToast();
  const [params] = useSearchParams();
  const organizationFilter = params.get('org') ?? '';
  const externalUsers = useOpsRequest<ItemsResponse<OpsUser>>('/api/ops/users', token);
  const [search, setSearch] = useState(organizationFilter);
  const [role, setRole] = useState('');
  const [status, setStatus] = useState('');
  const [sortKey, setSortKey] = useState<SortKey>('role');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [pendingStatus, setPendingStatus] = useState<'active' | 'suspended' | null>(null);
  const [saving, setSaving] = useState(false);
  const activeUsers = externalUsers;
  const isSelectable = (_user: OpsUser) => true;
  const [roleUser, setRoleUser] = useState<OpsUser | null>(null);
  const userItems = activeUsers.data?.items ?? [];
  const activeUserCount = userItems.filter(item => item.status === 'active').length;
  const organizationCount = new Set(userItems.map(item => item.organization).filter(Boolean)).size;
  const suspendedUserCount = userItems.filter(item => item.status === 'suspended').length;

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    const result = (activeUsers.data?.items ?? []).filter(item => {
      const queryMatch = !query || [item.display_name, item.email, item.organization, item.department].some(value => value.toLowerCase().includes(query));
      const orgMatch = !organizationFilter || item.organization.toLowerCase().includes(organizationFilter.toLowerCase());
      return queryMatch && orgMatch && (!role || item.role === role) && (!status || item.status === status);
    });
    return result.sort((left, right) => {
      const a = String(left[sortKey] ?? '');
      const b = String(right[sortKey] ?? '');
      return a.localeCompare(b, 'zh-CN') * (sortDirection === 'asc' ? 1 : -1);
    });
  }, [activeUsers.data, search, organizationFilter, role, status, sortKey, sortDirection]);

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

  const openPermissions = (user: OpsUser) => setRoleUser(user);
  const exportUsers = () => {
    exportCSV('operation-users.csv', ['姓名', '邮箱', '角色', '组织', '部门', '状态', '最近活跃'], filtered.map(item => [
      item.display_name, item.email, roleLabel(item.role), item.organization, item.department, item.status, item.last_active_at ?? ''
    ]));
    notify({ tone: 'success', title: '用户清单已导出', message: `${filtered.length} 个账号` });
  };

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="用户管理"
        description="查看客户组织下的用户身份、活跃情况、联系方式与访问权限。"
        actions={<>
          <Button compact onClick={exportUsers}><Icon name="download" size={14} />导出</Button>
          <Button compact onClick={() => { void activeUsers.reload(); notify({ tone: 'neutral', title: '用户数据已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <MiniStats items={[
        { icon: 'users', value: userItems.length, label: '外部用户总数' },
        { icon: 'activity', value: activeUserCount, label: '正常活跃账号' },
        { icon: 'organizations', value: organizationCount, label: '覆盖客户组织' },
        { icon: 'lock', value: suspendedUserCount, label: '已停用账号' }
      ]} />

      <DataPanel>
        <div className="gw-toolbar">
          <div className="gw-toolbar-left">
            <SearchInput value={search} onChange={setSearch} placeholder="搜索姓名、邮箱或组织" />
            <Select value={role} onChange={setRole} label="角色筛选">
              <option value="">全部角色</option>
              {externalRoleOptions.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
            </Select>
            <Select value={status} onChange={setStatus} label="状态筛选">
              <option value="">全部状态</option>
              <option value="active">正常</option>
              <option value="suspended">已停用</option>
            </Select>
          </div>
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">共 {filtered.length} 个用户</span>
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
          <TableShell footer={<><span>显示 {filtered.length} / {activeUsers.data?.items.length ?? 0} 个外部账号</span><span>系统账号请在“治理 / 系统用户”中管理</span></>}>
            <table className="gw-table ops-table">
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
                  <td><div className="gw-cell-main"><span className="gw-avatar">{item.display_name.slice(0, 1)}</span><div><strong>{item.display_name}</strong><div className="gw-cell-sub">{item.email}</div></div></div></td>
                  <td><span className={`ops-role-tag ops-role-${item.role}`}><i />{roleLabel(item.role)}</span></td>
                  <td><div className="ops-stacked-cell"><strong>{item.organization}</strong><span>{item.department}</span></div></td>
                  <td><StatusTag status={item.status} label={item.status === 'active' ? '正常' : item.status === 'suspended' ? '已停用' : item.status} /></td>
                  <td className="muted">{formatRelative(item.last_active_at)}</td>
                  <td className="muted tabular">{formatDateTime(item.created_at)}</td>
                  <td><button type="button" className="gw-link-button" onClick={() => openPermissions(item)}>查看权限</button></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </DataPanel>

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

      <Drawer open={Boolean(roleUser)} title="用户信息" subtitle={roleUser ? `${roleUser.display_name} · ${roleUser.email}` : ''} onClose={() => setRoleUser(null)}>
        {roleUser && <div className="ops-detail-stack">
          <div className="ops-permission-current">
            <span>所属客户</span>
            <strong>{roleUser.organization || '—'}</strong>
          </div>
          <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>外部用户</strong><p>外部用户使用客户控制台权限，系统账号请在“治理 / 系统用户”中管理。</p></div></div>
        </div>}
      </Drawer>
    </div>
  );
}
