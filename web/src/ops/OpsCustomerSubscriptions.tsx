import { useMemo, useState } from 'react';
import {
  Button,
  DataPanel,
  EmptyState,
  ErrorState,
  LoadingRows,
  MiniStats,
  Modal,
  Panel,
  PageHeader,
  SearchInput,
  Select,
  StatusTag,
  TableShell,
  useOpsRequest,
  useToast,
  formatCredits,
  formatDateTime,
  formatNumber
} from './components';
import { request } from '../lib/api';
import type { ItemResponse, ItemsResponse, OpsOrganization, OpsSubscriptionListResponse, OpsOrgSubscription } from './types';

interface SeatTemplateOption {
  seat_type: string;
  five_hour_credits: number;
  weekly_credits: number;
  monthly_credits: number;
}

interface PlanVersionOption {
  id: number;
  plan_code: string;
  plan_name: string;
  version_no: number;
  billing_mode: string;
  tier: string;
  price_cny_micro: number;
  period_type: string;
  validity_days?: number;
  seat_templates?: SeatTemplateOption[];
  status: string;
}

type PlanTab = 'coding_plan' | 'token_plan';

const tierLabels: Record<string, string> = {
  basic: '基础版',
  standard: '标准版',
  advanced: '高级版',
  flagship: '旗舰版'
};

const versionStatusLabels: Record<string, string> = {
  draft: '草稿',
  approved: '已审批',
  active: '生效中',
  retired: '已归档'
};

const statusLabels: Record<string, string> = {
  active: '生效中',
  suspended: '已暂停',
  expired: '已过期',
  canceled: '已取消'
};

function effectiveStatus(item: OpsOrgSubscription): string {
  if (item.status !== 'active') return item.status;
  if (item.expires_at && new Date(item.expires_at).getTime() < Date.now()) return 'expired';
  return 'active';
}

function toDaysAhead(days: number): string {
  const target = new Date();
  target.setDate(target.getDate() + days);
  return target.toISOString().slice(0, 10);
}

export default function OpsCustomerSubscriptionsPage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [tab, setTab] = useState<PlanTab>('coding_plan');
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [showProvision, setShowProvision] = useState(false);
  const [provisionOrg, setProvisionOrg] = useState('');
  const [provisionVersion, setProvisionVersion] = useState('');
  const [provisionSeats, setProvisionSeats] = useState('1');
  const [provisionExpiry, setProvisionExpiry] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const canProvision = role === 'ops_super_admin' || role === 'ops_admin';
  const subscriptions = useOpsRequest<OpsSubscriptionListResponse>(
    `/api/ops/customer-subscriptions?plan_type=${tab}`, token);
  const organizations = useOpsRequest<ItemsResponse<OpsOrganization>>('/api/ops/organizations', token);
  const planVersions = useOpsRequest<ItemsResponse<PlanVersionOption>>('/api/ops/plan-versions', token);

  const items = useMemo(() => subscriptions.data?.items ?? [], [subscriptions.data]);
  const summary = subscriptions.data?.summary;
  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    return items.filter(item => {
      const queryMatch = !query || [item.org_name, item.org_code, item.plan_name, item.tier]
        .some(value => value.toLowerCase().includes(query));
      return queryMatch && (!statusFilter || effectiveStatus(item) === statusFilter);
    });
  }, [items, search, statusFilter]);

  const activeVersions = useMemo(() => (planVersions.data?.items ?? [])
    .filter(version => version.billing_mode === tab && version.status === 'active'), [planVersions.data, tab]);
  const selectedVersion = useMemo(() => activeVersions.find(version => String(version.id) === provisionVersion), [activeVersions, provisionVersion]);
  const activeOrgs = useMemo(() => (organizations.data?.items ?? []).filter(org => org.status === 'active'), [organizations.data]);

  const openProvision = () => {
    setProvisionOrg(''); setProvisionVersion(''); setProvisionSeats('10');
    setProvisionExpiry(toDaysAhead(365));
    setShowProvision(true);
  };

  const chooseVersion = (value: string) => {
    setProvisionVersion(value);
    const version = activeVersions.find(item => String(item.id) === value);
    if (version) {
      setProvisionExpiry(toDaysAhead(version.validity_days && version.validity_days > 0 ? version.validity_days : 365));
    }
  };

  const submitProvision = async () => {
    const seats = Number.parseInt(provisionSeats, 10);
    if (!provisionOrg || !provisionVersion || !Number.isFinite(seats) || seats <= 0) {
      notify({ tone: 'neutral', title: '请完善订阅信息', message: '客户、套餐版本和席位数都是必填项。' });
      return;
    }
    setSubmitting(true);
    try {
      await request<ItemResponse<OpsOrgSubscription>>('/api/ops/customer-subscriptions', {
        method: 'POST',
        body: JSON.stringify({
          org_id: Number(provisionOrg),
          plan_version_id: Number(provisionVersion),
          seat_count: seats,
          expires_at: provisionExpiry ? new Date(`${provisionExpiry}T23:59:59+08:00`).toISOString() : undefined
        })
      }, token);
      notify({ tone: 'success', title: '订阅已开通', message: '客户订阅记录已生效，可通过席位发放为成员分配权益。' });
      setShowProvision(false);
      await subscriptions.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '开通订阅失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setSubmitting(false);
    }
  };

  const renderSeatCell = (item: OpsOrgSubscription) => {
    const exhausted = item.allocated_seats >= item.seat_count;
    return (
      <span className={exhausted ? 'text-warning' : undefined}>
        {formatNumber(item.allocated_seats)} / {formatNumber(item.seat_count)}
      </span>
    );
  };

  const renderWindowCell = (item: OpsOrgSubscription) => tab === 'coding_plan'
    ? `${formatCredits(item.five_hour_credits_micro)} / ${formatCredits(item.weekly_credits_micro)} / ${formatCredits(item.monthly_credits_micro)}`
    : formatCredits(item.monthly_credits_micro);

  return (
    <>
      <PageHeader
        title="客户订阅"
        description="查看并开通客户订阅的 Coding Plan / Token Plan，订阅额度由套餐版本决定，席位按套餐模板发放。"
        actions={canProvision && <Button compact tone="primary" onClick={openProvision}>开通订阅</Button>}
      />

      <MiniStats items={[
        { icon: 'overview', value: formatNumber(summary?.customer_count ?? 0), label: '订阅客户数' },
        { icon: 'users', value: formatNumber(summary?.total_seats ?? 0), label: '总订阅席位' },
        { icon: 'models', value: formatNumber(summary?.total_allocated_seats ?? 0), label: '总已分配席位' }
      ]} />

      <div className="ops-tabs" role="tablist" aria-label="Coding Plan 与 Token Plan 订阅">
        <button type="button" role="tab" aria-selected={tab === 'coding_plan'} className={tab === 'coding_plan' ? 'active' : ''} onClick={() => setTab('coding_plan')}>Coding Plan</button>
        <button type="button" role="tab" aria-selected={tab === 'token_plan'} className={tab === 'token_plan' ? 'active' : ''} onClick={() => setTab('token_plan')}>Token Plan</button>
      </div>

      <Panel
        title={tab === 'coding_plan' ? 'Coding Plan 订阅' : 'Token Plan 订阅'}
        description={tab === 'coding_plan'
          ? '按席位订阅，每席位享受 5 小时 / 周 / 月三窗口公平使用额度。'
          : '按席位订阅，每席位按自然月发放额度。'}
        actions={<>
          <SearchInput value={search} onChange={setSearch} placeholder="搜索客户 / 套餐 / 级别" />
          <Select value={statusFilter} onChange={setStatusFilter} label="订阅状态">
            <option value="">全部状态</option>
            <option value="active">生效中</option>
            <option value="expired">已过期</option>
            <option value="suspended">已暂停</option>
            <option value="canceled">已取消</option>
          </Select>
        </>}
      >
        <DataPanel>
          {subscriptions.loading && <LoadingRows columns={9} />}
          {subscriptions.error && <ErrorState message={subscriptions.error} onRetry={subscriptions.reload} />}
          {!subscriptions.loading && !subscriptions.error && filtered.length === 0 && (
            <EmptyState title="暂无订阅记录" description="开通订阅后，客户的席位与权益会显示在这里。" />
          )}
          {!subscriptions.loading && !subscriptions.error && filtered.length > 0 && (
            <TableShell footer={<span>显示 {filtered.length} / {items.length} 条订阅</span>}>
              <div className="ops-table-scroll">
                <table className="gw-table ops-table">
                  <thead>
                    <tr>
                      <th>客户</th>
                      <th>套餐版本</th>
                      <th>级别</th>
                      <th>订阅席位 / 已分配</th>
                      <th>{tab === 'coding_plan' ? '每席位额度（5h/周/月）' : '每席位月额度'}</th>
                      <th>有效期至</th>
                      <th>状态</th>
                      <th>客户余额（元）</th>
                      <th>开通时间</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filtered.map(item => {
                      const status = effectiveStatus(item);
                      return (
                        <tr key={item.id}>
                          <td>
                            <div className="ops-cell-primary">{item.org_name}</div>
                            <div className="ops-cell-muted">{item.org_code}</div>
                          </td>
                          <td>
                            <div className="ops-cell-primary">{item.plan_name || '—'}{item.version_no > 0 ? ` v${item.version_no}` : ''}</div>
                            <div className="ops-cell-muted">
                              {item.version_no > 0
                                ? <>版本{versionStatusLabels[item.version_status] ?? (item.version_status || '—')}{item.version_price_cny_micro > 0 && <> · {formatCredits(item.version_price_cny_micro)} 元/席位周期</>}</>
                                : '未绑定套餐版本'}
                            </div>
                          </td>
                          <td>{tierLabels[item.tier] ?? item.tier}</td>
                          <td className="tabular">{renderSeatCell(item)}</td>
                          <td className="tabular">{renderWindowCell(item)}</td>
                          <td className="tabular">{formatDateTime(item.expires_at)}</td>
                          <td><StatusTag status={status === 'active' ? 'active' : 'expired'} label={statusLabels[status] ?? status} /></td>
                          <td className="tabular">{formatCredits(item.org_balance_cny_micro)}</td>
                          <td className="tabular">{formatDateTime(item.synced_at)}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </TableShell>
          )}
        </DataPanel>
      </Panel>

      <Modal
        open={showProvision}
        title="开通订阅"
        description="订阅额度快照取自套餐版本的席位模板，开通后立即可见；席位分配请在客户席位发放流程中处理。"
        width={560}
        onClose={() => setShowProvision(false)}
        footer={<>
          <Button compact onClick={() => setShowProvision(false)} disabled={submitting}>取消</Button>
          <Button compact tone="primary" disabled={submitting} onClick={submitProvision}>确认开通</Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="gw-field">
            <span>客户</span>
            <select className="gw-select" value={provisionOrg} onChange={event => setProvisionOrg(event.target.value)}>
              <option value="">选择客户组织</option>
              {activeOrgs.map(org => <option key={org.id} value={org.id}>{org.name}（{org.code}）</option>)}
            </select>
          </label>
          <label className="gw-field">
            <span>套餐版本（{tab === 'coding_plan' ? 'Coding Plan' : 'Token Plan'}）</span>
            <select className="gw-select" value={provisionVersion} onChange={event => chooseVersion(event.target.value)}>
              <option value="">选择已发布的套餐版本</option>
              {activeVersions.map(version => (
                <option key={version.id} value={version.id}>
                  {version.plan_name} v{version.version_no}（{tierLabels[version.tier] ?? version.tier}）
                </option>
              ))}
            </select>
          </label>
          <label className="gw-field">
            <span>订阅席位数</span>
            <input className="gw-input" type="number" min={1} value={provisionSeats}
              onChange={event => setProvisionSeats(event.target.value)} />
          </label>
          <label className="gw-field">
            <span>有效期至</span>
            <input className="gw-input" type="date" value={provisionExpiry}
              onChange={event => setProvisionExpiry(event.target.value)} />
          </label>
        </div>
        {selectedVersion && (() => {
          const template = (selectedVersion.seat_templates ?? []).find(item => item.seat_type === tab);
          return (
            <div className="ops-panel-head" style={{ marginTop: 10 }}>
              <div className="gw-panel-subtitle">
                {selectedVersion.price_cny_micro > 0 && <>价格 {formatCredits(selectedVersion.price_cny_micro)} 元/席位周期 · </>}
                {template && tab === 'coding_plan' && <>每席位额度：5h {formatCredits(template.five_hour_credits * 1_000_000)} / 周 {formatCredits(template.weekly_credits * 1_000_000)} / 月 {formatCredits(template.monthly_credits * 1_000_000)}</>}
                {template && tab === 'token_plan' && <>每席位月额度：{formatCredits(template.monthly_credits * 1_000_000)}</>}
                {!template && <>该版本未配置席位模板，开通后请补配席位模板。</>}
              </div>
            </div>
          );
        })()}
      </Modal>
    </>
  );
}
