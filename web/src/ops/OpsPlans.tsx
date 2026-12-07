import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button, ConfirmDialog, EmptyState, ErrorState, Icon, LoadingRows, Modal, PageHeader, Panel,
  SearchInput, Select, StatusTag, TableShell, formatDateTime, useOpsRequest, useToast
} from './components';
import type { ItemsResponse } from './types';

interface PlanShell {
  id: number;
  code: string;
  name: string;
  description: string;
  billing_mode: string;
  status: string;
  current_version_no: number;
  created_at: string;
}

interface PlanVersionSeatTemplate {
  seat_type: string;
  scene_ratio_selector: string;
  five_hour_credits: number;
  weekly_credits: number;
  monthly_credits: number;
  rate_limit_tps: number;
  rate_limit_rpm: number;
  rate_limit_tpm: number;
  concurrency_limit: number;
  overflow_policy: string;
}

interface PlanVersion {
  id: number;
  plan_id: number;
  plan_code: string;
  plan_name: string;
  version_no: number;
  billing_mode: string;
  period_type: string;
  validity_days?: number;
  base_credits: number;
  balance_credits: number;
  overflow_policy: string;
  rate_limit_tps: number;
  rate_limit_rpm: number;
  rate_limit_tpm: number;
  concurrency_limit: number;
  models: string[];
  seat_templates: PlanVersionSeatTemplate[];
  status: string;
  created_by_name: string;
  approved_by_name: string;
  reason: string;
  created_at: string;
}

type PendingAction =
  | { kind: 'approve' | 'publish'; item: PlanVersion }
  | { kind: 'disable'; item: PlanShell }
  | null;

const billingLabels: Record<string, string> = {
  balance: '余额消费', period: '周期权益包', seat: '席位订阅', hybrid: '混合模式'
};
const periodLabels: Record<string, string> = {
  monthly: '自然月', quarterly: '季度', yearly: '自然年', custom: '自定义'
};
const overflowLabels: Record<string, string> = {
  reject: '拒绝请求', downgrade: '降级模型', organizational_pool: '组织公共池', booster: '加油包'
};
const statusLabels: Record<string, string> = {
  draft: '待审批', approved: '已审批', active: '生效中', retired: '已归档', disabled: '已停用'
};

export default function OpsPlansPage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [search, setSearch] = useState('');
  const [selectedPlan, setSelectedPlan] = useState<PlanShell | null>(null);
  const [showVersionForm, setShowVersionForm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<PendingAction>(null);
  const [form, setForm] = useState({
    billing_mode: 'balance', period_type: 'monthly', validity_days: '', base_credits: '0',
    balance_credits: '1000000', overflow_policy: 'reject', rate_limit_tps: '0',
    rate_limit_rpm: '0', rate_limit_tpm: '0', concurrency_limit: '0',
    models: '', reason: ''
  });

  const plans = useOpsRequest<ItemsResponse<PlanShell>>('/api/ops/plans', token);
  const versions = useOpsRequest<ItemsResponse<PlanVersion>>(selectedPlan ? `/api/ops/plan-versions?plan_id=${selectedPlan.id}` : null, token);
  const canManage = role === 'ops_super_admin' || role === 'ops_admin' || role === 'ops_finance_admin';

  const filteredPlans = useMemo(() => {
    const query = search.toLowerCase().trim();
    return (plans.data?.items ?? []).filter(item =>
      !query || [item.code, item.name, item.billing_mode].some(value => value.toLowerCase().includes(query)));
  }, [plans.data, search]);

  const createVersion = async () => {
    if (!selectedPlan || !form.reason.trim()) {
      notify({ tone: 'neutral', title: '请完善版本信息', message: '变更原因是必填项。' });
      return;
    }
    setBusy(true);
    try {
      await request(`/api/ops/plans/${selectedPlan.id}/versions`, {
        method: 'POST',
        body: JSON.stringify({
          billing_mode: form.billing_mode, period_type: form.period_type,
          validity_days: form.validity_days ? Number(form.validity_days) : undefined,
          base_credits: Number(form.base_credits), balance_credits: Number(form.balance_credits),
          overflow_policy: form.overflow_policy,
          rate_limit_tps: Number(form.rate_limit_tps), rate_limit_rpm: Number(form.rate_limit_rpm),
          rate_limit_tpm: Number(form.rate_limit_tpm), concurrency_limit: Number(form.concurrency_limit),
          models: form.models ? form.models.split(/[,\s]+/).map(value => value.trim()).filter(Boolean) : [],
          reason: form.reason.trim()
        })
      }, token);
      notify({ tone: 'success', title: '套餐版本已提交', message: `${selectedPlan.name} 新版本进入待审批。` });
      setShowVersionForm(false);
      setForm({ billing_mode: selectedPlan.billing_mode, period_type: 'monthly', validity_days: '', base_credits: '0', balance_credits: '1000000', overflow_policy: 'reject', rate_limit_tps: '0', rate_limit_rpm: '0', rate_limit_tpm: '0', concurrency_limit: '0', models: '', reason: '' });
      await versions.reload();
      await plans.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '提交套餐版本失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const performAction = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      if (pending.kind === 'disable') {
        await request(`/api/ops/plans/${pending.item.id}/disable`, { method: 'POST', body: JSON.stringify({}) }, token);
        notify({ tone: 'success', title: '套餐已停用', message: `${pending.item.name} 已停止签约。` });
      } else {
        await request(`/api/ops/plan-versions/${pending.item.id}/${pending.kind}`, { method: 'POST', body: JSON.stringify({}) }, token);
        notify({ tone: 'success', title: '套餐版本已更新', message: `${pending.item.plan_name} v${pending.item.version_no} ${pending.kind === 'approve' ? '已审批' : '已发布'}` });
      }
      setPending(null);
      await versions.reload();
      await plans.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '套餐操作失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="套餐管理"
        description="组织级套餐模板：版本化额度、限流、模型范围与席位权益，发布后供合同签约。"
        meta={<span className="ops-count-badge tabular">{plans.data?.items.length ?? 0} 个套餐 · {versions.data?.items.filter(item => item.status === 'draft').length ?? 0} 待审批</span>}
        actions={<Button compact onClick={() => { void plans.reload(); if (selectedPlan) void versions.reload(); }}><Icon name="refresh" size={14} />刷新</Button>}
      />

      <div className="ops-summary-strip">
        <div><span>套餐总数</span><strong className="tabular">{plans.data?.items.length ?? 0}</strong><small>组织级商业模板</small></div>
        <div><span>待审批版本</span><strong className="tabular">{versions.data?.items.filter(item => item.status === 'draft').length ?? 0}</strong><small>需不同账号审批</small></div>
        <div><span>版本不可变</span><strong>是</strong><small>发布后只能发新版本</small></div>
        <div><span>当前角色</span><strong>{canManage ? '可管理' : '只读'}</strong><small>操作全部写入审计</small></div>
      </div>

      <div className="ops-dashboard-grid">
        <Panel title="套餐目录" description="创建入口暂由 API 提供，页面先支持版本治理与签约。" actions={<SearchInput value={search} onChange={setSearch} placeholder="搜索编码 / 名称" />}>
          {plans.loading && !plans.data ? <LoadingRows columns={5} /> : plans.error ? <ErrorState message={plans.error} onRetry={plans.reload} /> : filteredPlans.length === 0 ? (
            <EmptyState title="暂无套餐" description="通过 API 创建套餐后在此管理版本。" />
          ) : (
            <TableShell footer={<span>{filteredPlans.length} 个套餐</span>}>
              <table className="ops-table ops-compact-table">
                <thead><tr><th>编码</th><th>名称</th><th>计费模式</th><th>当前版本</th><th>状态</th><th className="action-col">操作</th></tr></thead>
                <tbody>{filteredPlans.map(item => (
                  <tr key={item.id} className={selectedPlan?.id === item.id ? 'ops-row-selected' : ''}>
                    <td className="ops-code">{item.code}</td>
                    <td><strong>{item.name}</strong><span className="ops-subline">{item.description || '—'}</span></td>
                    <td>{billingLabels[item.billing_mode] ?? item.billing_mode}</td>
                    <td className="numeric tabular">v{item.current_version_no}</td>
                    <td><StatusTag status={item.status === 'active' ? 'success' : 'danger'} label={item.status === 'active' ? '启用' : '停用'} /></td>
                    <td className="action-col"><div className="ops-row-actions">
                      <button type="button" className="ops-row-action" onClick={() => setSelectedPlan(item)}>版本管理</button>
                      {canManage && item.status === 'active' && <button type="button" className="ops-row-action danger" onClick={() => setPending({ kind: 'disable', item })}>停用</button>}
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
        </Panel>

        <Panel
          title={selectedPlan ? `${selectedPlan.name} 版本` : '套餐版本'}
          description={selectedPlan ? `${selectedPlan.code} · 当前 v${selectedPlan.current_version_no}` : '选择左侧套餐查看版本'}
          actions={canManage && selectedPlan ? <Button compact tone="primary" onClick={() => setShowVersionForm(true)}><Icon name="plus" size={14} />提交新版本</Button> : undefined}
        >
          {!selectedPlan ? <EmptyState title="请选择套餐" description="选择左侧套餐管理其版本。" /> : versions.loading && !versions.data ? <LoadingRows columns={6} /> : versions.error ? <ErrorState message={versions.error} onRetry={versions.reload} /> : !versions.data?.items.length ? (
            <EmptyState title="暂无版本" description="提交新版本后在此审批与发布。" />
          ) : (
            <TableShell footer={<><span>{versions.data.items.length} 个版本</span><span>发布自动归档旧版本</span></>}>
              <table className="ops-table ops-compact-table">
                <thead><tr><th>版本</th><th>模式 / 周期</th><th className="numeric">额度</th><th className="numeric">限流 TPS/RPM/TPM/并发</th><th>模型范围</th><th>状态</th><th className="action-col">操作</th></tr></thead>
                <tbody>{versions.data.items.map(item => (
                  <tr key={item.id}>
                    <td><strong>v{item.version_no}</strong><span className="ops-subline">#{item.id} · {formatDateTime(item.created_at)}</span></td>
                    <td>{billingLabels[item.billing_mode]}<span className="ops-subline">{periodLabels[item.period_type]}{item.validity_days ? ` · ${item.validity_days} 天` : ''}</span></td>
                    <td className="numeric tabular">{item.billing_mode === 'balance' ? item.balance_credits.toLocaleString() : item.base_credits.toLocaleString()}</td>
                    <td className="numeric tabular">{item.rate_limit_tps || '—'} / {item.rate_limit_rpm || '—'} / {item.rate_limit_tpm || '—'} / {item.concurrency_limit || '—'}</td>
                    <td>{item.models.length ? item.models.join('、') : '全部模型'}</td>
                    <td><StatusTag status={item.status === 'active' ? 'success' : item.status === 'approved' ? 'warning' : item.status === 'draft' ? 'neutral' : 'danger'} label={statusLabels[item.status]} /></td>
                    <td className="action-col"><div className="ops-row-actions">
                      {canManage && item.status === 'draft' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'approve', item })}>审批</button>}
                      {canManage && item.status === 'approved' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'publish', item })}>发布</button>}
                      {!canManage || !['draft', 'approved'].includes(item.status) ? <span className="muted">—</span> : null}
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      </div>

      <Modal
        open={showVersionForm}
        title="提交新套餐版本"
        description="提交后进入待审批状态，发布后生效且不可修改。"
        width={720}
        onClose={() => setShowVersionForm(false)}
        footer={<>
          <Button compact onClick={() => setShowVersionForm(false)} disabled={busy}>取消</Button>
          <Button compact tone="primary" disabled={busy || !form.reason.trim()} onClick={createVersion}>提交版本</Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>计费模式</span>
            <select value={form.billing_mode} onChange={event => setForm(value => ({ ...value, billing_mode: event.target.value }))}>
              <option value="balance">余额消费</option><option value="period">周期权益包</option><option value="seat">席位订阅</option><option value="hybrid">混合模式</option>
            </select>
          </label>
          <label className="ops-field"><span>计费周期</span>
            <select value={form.period_type} onChange={event => setForm(value => ({ ...value, period_type: event.target.value }))}>
              <option value="monthly">自然月</option><option value="quarterly">季度</option><option value="yearly">自然年</option><option value="custom">自定义</option>
            </select>
          </label>
          <label className="ops-field"><span>{form.billing_mode === 'balance' ? '初始余额 credits' : '每周期额度 credits'}</span>
            <input type="number" min={0} value={form.billing_mode === 'balance' ? form.balance_credits : form.base_credits} onChange={event => setForm(value => form.billing_mode === 'balance' ? { ...value, balance_credits: event.target.value } : { ...value, base_credits: event.target.value })} />
          </label>
          <label className="ops-field"><span>有效期（天，可选）</span><input type="number" min={1} value={form.validity_days} onChange={event => setForm(value => ({ ...value, validity_days: event.target.value }))} /></label>
          <label className="ops-field"><span>额度耗尽策略</span>
            <select value={form.overflow_policy} onChange={event => setForm(value => ({ ...value, overflow_policy: event.target.value }))}>
              {Object.entries(overflowLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
          </label>
          <label className="ops-field"><span>TPS</span><input type="number" min={0} value={form.rate_limit_tps} onChange={event => setForm(value => ({ ...value, rate_limit_tps: event.target.value }))} /></label>
          <label className="ops-field"><span>RPM</span><input type="number" min={0} value={form.rate_limit_rpm} onChange={event => setForm(value => ({ ...value, rate_limit_rpm: event.target.value }))} /></label>
          <label className="ops-field"><span>TPM</span><input type="number" min={0} value={form.rate_limit_tpm} onChange={event => setForm(value => ({ ...value, rate_limit_tpm: event.target.value }))} /></label>
          <label className="ops-field"><span>并发</span><input type="number" min={0} value={form.concurrency_limit} onChange={event => setForm(value => ({ ...value, concurrency_limit: event.target.value }))} /></label>
          <label className="ops-field"><span>模型范围（逗号分隔，空=全部）</span><input type="text" value={form.models} placeholder="gpt-4o-mini, gpt-4o" onChange={event => setForm(value => ({ ...value, models: event.target.value }))} /></label>
          <label className="ops-field ops-form-grid single"><span>变更原因</span><input type="text" value={form.reason} placeholder="例如：季度续约上调额度" onChange={event => setForm(value => ({ ...value, reason: event.target.value }))} /></label>
        </div>
      </Modal>

      <ConfirmDialog
        open={Boolean(pending)}
        title={pending?.kind === 'disable' ? '停用套餐' : pending?.kind === 'publish' ? '发布套餐版本' : '审批套餐版本'}
        description={pending?.kind === 'publish' ? '发布后自动归档旧版本，仅影响后续新签约。' : '确认执行当前操作？操作将写入审计日志。'}
        confirmLabel={pending?.kind === 'disable' ? '确认停用' : pending?.kind === 'publish' ? '确认发布' : '确认审批'}
        tone={pending?.kind === 'disable' ? 'danger' : 'primary'}
        busy={busy}
        onClose={() => setPending(null)}
        onConfirm={() => { void performAction(); }}
      >
        {pending && <div className="ops-impact-box">
          <span>操作对象</span>
          <strong>{pending.kind === 'disable' ? `${pending.item.name} · ${pending.item.code}` : `${pending.item.plan_name} · v${pending.item.version_no}`}</strong>
        </div>}
      </ConfirmDialog>
    </div>
  );
}
