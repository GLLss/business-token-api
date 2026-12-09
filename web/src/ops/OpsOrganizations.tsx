import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Button,
  DataPanel,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  MiniStats,
  Modal,
  PageHeader,
  SearchInput,
  Select,
  StatusTag,
  TableShell,
  useOpsRequest,
  useToast
} from './components';
import { request } from '../lib/api';
import type { ItemsResponse, OpsOrganization } from './types';

interface OrgRow extends OpsOrganization {
  admin_name: string;
  ip_whitelist: string[];
}

export default function OpsOrganizationsPage({ token }: { token: string }) {
  const notify = useToast();
  const navigate = useNavigate();
  const organizations = useOpsRequest<ItemsResponse<OrgRow>>('/api/ops/organizations', token);
  const [selectedID, setSelectedID] = useState<number | null>(null);
  const [organizationSearch, setOrganizationSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [creating, setCreating] = useState(false);
  const [newCode, setNewCode] = useState('');
  const [newName, setNewName] = useState('');
  const [newTimezone, setNewTimezone] = useState('Asia/Shanghai');
  const [adminEmail, setAdminEmail] = useState('');
  const [settingsOrg, setSettingsOrg] = useState<OrgRow | null>(null);
  const [ipWhitelistText, setIpWhitelistText] = useState('');
  const [adminEmailInput, setAdminEmailInput] = useState('');
  const [savingSettings, setSavingSettings] = useState(false);

  const items = useMemo(() => organizations.data?.items ?? [], [organizations.data]);
  const activeOrganizations = items.filter(item => item.status === 'active').length;
  const whitelistOrganizations = items.filter(item => (item.ip_whitelist ?? []).length > 0).length;
  const quotaWarnings = items.filter(item => item.remaining_micro_credits < 1_500_000_000).length;
  const filteredOrganizations = useMemo(() => {
    const query = organizationSearch.trim().toLowerCase();
    if (!query) return items;
    return items.filter(item => {
      const queryMatch = !query || [item.name, item.code, item.admin_email, item.plan_info]
        .some(value => value.toLowerCase().includes(query));
      return queryMatch && (!statusFilter || item.status === statusFilter);
    });
  }, [items, organizationSearch, statusFilter]);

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

  const openSettings = (org: OrgRow) => {
    setSettingsOrg(org);
    setIpWhitelistText((org.ip_whitelist ?? []).join('\n'));
    setAdminEmailInput('');
  };

  const saveIpWhitelist = async () => {
    if (!settingsOrg) return;
    const cidrs = ipWhitelistText.split(/\n+/).map(value => value.trim()).filter(Boolean);
    setSavingSettings(true);
    try {
      await request(`/api/ops/organizations/${settingsOrg.id}/ip-whitelist`, {
        method: 'PUT', body: JSON.stringify({ cidrs })
      }, token);
      notify({ tone: 'success', title: 'IP 白名单已更新', message: `${settingsOrg.name} 共 ${cidrs.length} 条规则` });
      await organizations.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '更新 IP 白名单失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSavingSettings(false);
    }
  };

  const saveAdmin = async () => {
    if (!settingsOrg || !adminEmailInput.trim()) {
      notify({ tone: 'neutral', title: '请填写管理员邮箱', message: '管理员必须是已注册的活跃用户。' });
      return;
    }
    setSavingSettings(true);
    try {
      await request(`/api/ops/organizations/${settingsOrg.id}/admin`, {
        method: 'POST', body: JSON.stringify({ email: adminEmailInput.trim() })
      }, token);
      notify({ tone: 'success', title: '客户管理员已更新', message: `${settingsOrg.name} 管理员：${adminEmailInput.trim()}` });
      setAdminEmailInput('');
      await organizations.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '更新管理员失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSavingSettings(false);
    }
  };

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="客户管理"
        description="管理企业客户、访问策略与资源配额，实时掌握额度与订阅健康度。"
        actions={<>
          <Button compact onClick={() => void organizations.reload()}><Icon name="refresh" size={14} />刷新</Button>
          <Button compact tone="primary" onClick={() => setShowCreate(true)}><Icon name="plus" size={14} />新建客户</Button>
        </>}
      />

      <MiniStats items={[
        { icon: 'organizations', value: items.length, label: '客户总数' },
        { icon: 'check', value: activeOrganizations, label: '正常服务客户' },
        { icon: 'server', value: whitelistOrganizations, label: '已配置 IP 白名单' },
        { icon: 'warning', value: quotaWarnings, label: '额度预警客户' }
      ]} />

      <DataPanel>
        <div className="gw-toolbar">
          <SearchInput value={organizationSearch} onChange={setOrganizationSearch} placeholder="搜索客户名称或管理员" />
          <Select value={statusFilter} onChange={setStatusFilter} label="按状态筛选客户">
            <option value="">全部状态</option>
            <option value="active">正常</option>
            <option value="suspended">已停用</option>
          </Select>
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">共 {filteredOrganizations.length} 个客户</span>
        </div>
        {organizations.loading && !organizations.data ? <LoadingRows columns={7} rows={8} /> : organizations.error ? <ErrorState message={organizations.error} onRetry={organizations.reload} /> : filteredOrganizations.length === 0 ? <EmptyState title="没有匹配的客户" description="调整客户搜索条件。" /> : (
          <TableShell footer={<><span>显示 {filteredOrganizations.length} / {items.length} 个客户</span><span>客户级合同、额度与访问策略统一管理</span></>}>
            <table className="gw-table ops-table ops-compact-table">
              <thead><tr>
                <th>客户名称</th><th>管理员</th><th>IP 白名单</th><th>用户数</th>
                <th>剩余额度</th><th>订阅</th><th>状态</th><th>操作</th>
              </tr></thead>
              <tbody>{filteredOrganizations.map(item => (
                <tr key={item.id} className={selectedID === item.id ? 'selected' : ''} onClick={() => setSelectedID(item.id)}>
                  <td><div className="gw-cell-main"><span className="gw-avatar">{item.name.slice(0, 1)}</span><div><strong>{item.name}</strong><div className="gw-cell-sub">ID · {item.code}</div></div></div></td>
                  <td>{item.admin_name || <span className="muted">未设置</span>}</td>
                  <td>{(item.ip_whitelist ?? []).length ? <div className="gw-tag-list">{item.ip_whitelist.slice(0, 2).map(ip => <span className="gw-code-tag" key={ip}>{ip}</span>)}</div> : <span className="muted">不限</span>}</td>
                  <td className="tabular">{item.member_count}</td>
                  <td className="tabular">{(item.remaining_micro_credits / 1_000_000).toLocaleString()}</td>
                  <td>{item.billing_mode === 'coding_plan' ? 'Coding Plan' : item.billing_mode === 'token_plan' ? 'Token Plan' : 'API'}</td>
                  <td><StatusTag status={item.status === 'active' ? 'success' : 'danger'} label={item.status === 'active' ? '正常' : item.status} /></td>
                  <td><div className="gw-inline-actions">
                    <button
                      type="button"
                      className="gw-link-button"
                      onClick={event => { event.stopPropagation(); navigate(`/ops/users?org=${encodeURIComponent(item.name)}`); }}
                    >用户管理</button>
                    <button
                      type="button"
                      className="gw-link-button"
                      onClick={event => { event.stopPropagation(); openSettings(item); }}
                    >设置</button>
                  </div></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </DataPanel>

      <Modal
        open={showCreate}
        title="新建客户"
        description="创建B端客户组织并指定初始管理员。"
        width={640}
        onClose={() => setShowCreate(false)}
        footer={<>
          <Button compact onClick={() => setShowCreate(false)} disabled={creating}>取消</Button>
          <Button compact tone="primary" disabled={creating} onClick={createOrganization}>创建客户</Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>客户编码</span><input type="text" value={newCode} placeholder="如 acme" onChange={event => setNewCode(event.target.value)} /></label>
          <label className="ops-field"><span>客户名称</span><input type="text" value={newName} placeholder="客户全称" onChange={event => setNewName(event.target.value)} /></label>
          <label className="ops-field"><span>时区</span><input type="text" value={newTimezone} onChange={event => setNewTimezone(event.target.value)} /></label>
          <label className="ops-field"><span>管理员邮箱（已有用户）</span><input type="email" value={adminEmail} onChange={event => setAdminEmail(event.target.value)} /></label>
        </div>
      </Modal>

      <Modal
        open={Boolean(settingsOrg)}
        title="客户设置"
        description={settingsOrg ? `${settingsOrg.name} · ${settingsOrg.code}` : ''}
        width={640}
        onClose={() => setSettingsOrg(null)}
        footer={<Button compact onClick={() => setSettingsOrg(null)}>关闭</Button>}
      >
        <div className="ops-detail-stack">
          <div>
            <label className="ops-field"><span>IP 白名单（每行一条 IP 或 CIDR，留空表示不限）</span>
              <textarea
                rows={5}
                value={ipWhitelistText}
                placeholder={'203.0.113.0/24\n198.51.100.7'}
                onChange={event => setIpWhitelistText(event.target.value)}
              />
            </label>
            <div className="ops-form-actions">
              <Button compact tone="primary" disabled={savingSettings || !settingsOrg} onClick={() => { void saveIpWhitelist(); }}>保存白名单</Button>
            </div>
          </div>
          <div>
            <label className="ops-field"><span>客户管理员（设置为已注册的活跃用户）</span>
              <input
                type="email"
                value={adminEmailInput}
                placeholder={settingsOrg?.admin_email || 'admin@example.com'}
                onChange={event => setAdminEmailInput(event.target.value)}
              />
            </label>
            <div className="ops-form-actions">
              <Button compact tone="primary" disabled={savingSettings || !settingsOrg} onClick={() => { void saveAdmin(); }}>保存管理员</Button>
            </div>
          </div>
        </div>
      </Modal>
    </div>
  );
}
