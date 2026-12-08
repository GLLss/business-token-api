import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button,
  ConfirmDialog,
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
  formatCredits,
  formatDateTime,
  formatNumber,
  useOpsRequest,
  useToast
} from './components';
import type { ItemsResponse } from './types';

interface PlanShell {
  id: number;
  code: string;
  name: string;
  description: string;
  billing_mode: string;
  tier: string;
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
  tier: string;
  price_cny_micro: number;
  price_cny: number;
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

type PlanTab = 'plans' | 'history';

interface CodingPlanForm {
  tier: string;
  period_type: string;
  validity_days: string;
  overflow_policy: string;
  models: string;
  seat_five_hour_credits: string;
  seat_weekly_credits: string;
  seat_monthly_credits: string;
  seat_rate_limit_tps: string;
  seat_rate_limit_rpm: string;
  seat_rate_limit_tpm: string;
  seat_concurrency_limit: string;
  seat_overflow_policy: string;
  reason: string;
}

const tierLabels: Record<string, string> = {
  basic: '基础版', standard: '标准版', advanced: '高级版', flagship: '旗舰版'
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

const versionToForm = (version: PlanVersion): CodingPlanForm => {
  const seat = version.seat_templates.find(item => item.seat_type === 'coding_plan');
  return {
    tier: version.tier,
    period_type: version.period_type,
    validity_days: version.validity_days ? String(version.validity_days) : '',
    overflow_policy: version.overflow_policy,
    models: version.models.join(', '),
    seat_five_hour_credits: String(seat?.five_hour_credits ?? 0),
    seat_weekly_credits: String(seat?.weekly_credits ?? 0),
    seat_monthly_credits: String(seat?.monthly_credits ?? 0),
    seat_rate_limit_tps: String(seat?.rate_limit_tps ?? 0),
    seat_rate_limit_rpm: String(seat?.rate_limit_rpm ?? 0),
    seat_rate_limit_tpm: String(seat?.rate_limit_tpm ?? 0),
    seat_concurrency_limit: String(seat?.concurrency_limit ?? 0),
    seat_overflow_policy: seat?.overflow_policy ?? 'booster',
    reason: ''
  };
};


function seatSummary(version?: PlanVersion): string {
  const seat = version?.seat_templates.find(item => item.seat_type === 'coding_plan');
  if (!seat) return '—';
  const values = [
    seat.five_hour_credits > 0 ? `5h ${formatCredits(seat.five_hour_credits)} Credits` : '',
    seat.weekly_credits > 0 ? `周 ${formatCredits(seat.weekly_credits)} Credits` : '',
    seat.monthly_credits > 0 ? `月 ${formatCredits(seat.monthly_credits)} Credits` : ''
  ].filter(Boolean);
  return values.length ? values.join(' · ') : '—';
}

function rateSummary(version?: PlanVersion): string {
  if (!version) return '—';
  const values = [
    version.rate_limit_tps > 0 ? `${formatNumber(version.rate_limit_tps)} TPS` : '',
    version.rate_limit_rpm > 0 ? `${formatNumber(version.rate_limit_rpm)} RPM` : '',
    version.rate_limit_tpm > 0 ? `${formatNumber(version.rate_limit_tpm)} TPM` : '',
    version.concurrency_limit > 0 ? `${formatNumber(version.concurrency_limit)} 并发` : ''
  ].filter(Boolean);
  return values.length ? values.join(' / ') : '—';
}

export default function OpsCodingPlansPage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [tab, setTab] = useState<PlanTab>('plans');
  const [historySearch, setHistorySearch] = useState('');
  const [editingPlan, setEditingPlan] = useState<PlanShell | null>(null);
  const [editingVersion, setEditingVersion] = useState<PlanVersion | null>(null);
  const [form, setForm] = useState<CodingPlanForm | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmSave, setConfirmSave] = useState(false);
  const [pendingDisable, setPendingDisable] = useState<PlanShell | null>(null);

  const plans = useOpsRequest<ItemsResponse<PlanShell>>('/api/ops/plans', token);
  const versions = useOpsRequest<ItemsResponse<PlanVersion>>('/api/ops/plan-versions?plan_id=0', token);
  const canEdit = role === 'ops_super_admin' || role === 'ops_admin';
  const canDisable = canEdit || role === 'ops_finance_admin';

  const codingPlans = useMemo(() =>
    (plans.data?.items ?? []).filter(item => item.billing_mode === 'coding_plan'),
  [plans.data]);

  const codingVersions = useMemo(() =>
    (versions.data?.items ?? []).filter(item => item.billing_mode === 'coding_plan'),
  [versions.data]);

  const activeVersionByPlanID = useMemo(() => {
    const result = new Map<number, PlanVersion>();
    codingVersions.forEach(item => {
      if (item.status === 'active') result.set(item.plan_id, item);
    });
    return result;
  }, [codingVersions]);

  const filteredVersions = useMemo(() => {
    const query = historySearch.trim().toLowerCase();
    if (!query) return codingVersions;
    return codingVersions.filter(item => item.plan_code.toLowerCase().includes(query));
  }, [codingVersions, historySearch]);

  const openEdit = (plan: PlanShell) => {
    const version = activeVersionByPlanID.get(plan.id) ??
      codingVersions.find(item => item.plan_id === plan.id && item.version_no === plan.current_version_no);
    if (!version) {
      notify({ tone: 'neutral', title: '暂不可编辑', message: '未找到该套餐的当前版本。' });
      return;
    }
    setEditingPlan(plan);
    setEditingVersion(version);
    setForm(versionToForm(version));
  };

  const saveVersion = async () => {
    if (!editingPlan || !editingVersion || !form) return;
    if (!form.reason.trim()) {
      notify({ tone: 'neutral', title: '请填写变更原因', message: '版本记录需要说明本次调整。' });
      setConfirmSave(false);
      return;
    }
    if (!Number(form.seat_five_hour_credits) && !Number(form.seat_weekly_credits) && !Number(form.seat_monthly_credits)) {
      notify({ tone: 'neutral', title: '请配置席位权益', message: '至少填写一个周期窗口的席位 Credits。' });
      setConfirmSave(false);
      return;
    }

    setBusy(true);
    try {
      const result = await request<{ item: PlanVersion }>(`/api/ops/plans/${editingPlan.id}/versions`, {
        method: 'POST',
        body: JSON.stringify({
          plan_id: editingPlan.id,
          billing_mode: 'coding_plan',
          tier: form.tier,
          price_cny_micro: editingVersion.price_cny_micro,
          period_type: form.period_type,
          validity_days: form.validity_days ? Number(form.validity_days) : undefined,
          base_credits: 0,
          balance_credits: 0,
          overflow_policy: form.overflow_policy,
          rate_limit_tps: Number(form.seat_rate_limit_tps),
          rate_limit_rpm: Number(form.seat_rate_limit_rpm),
          rate_limit_tpm: Number(form.seat_rate_limit_tpm),
          concurrency_limit: Number(form.seat_concurrency_limit),
          models: form.models ? form.models.split(/[,\s]+/).map(value => value.trim()).filter(Boolean) : [],
          seat_templates: [{
            seat_type: 'coding_plan',
            scene_ratio_selector: editingVersion.seat_templates.find(seat => seat.seat_type === 'coding_plan')?.scene_ratio_selector ?? 'chat',
            five_hour_credits: Number(form.seat_five_hour_credits),
            weekly_credits: Number(form.seat_weekly_credits),
            monthly_credits: Number(form.seat_monthly_credits),
            rate_limit_tps: Number(form.seat_rate_limit_tps),
            rate_limit_rpm: Number(form.seat_rate_limit_rpm),
            rate_limit_tpm: Number(form.seat_rate_limit_tpm),
            concurrency_limit: Number(form.seat_concurrency_limit),
            overflow_policy: form.seat_overflow_policy
          }],
          reason: form.reason.trim(),
          immediate: true
        })
      }, token);
      notify({
        tone: 'success',
        title: '新版本已生效',
        message: `${editingPlan.name} v${result.item.version_no} 已创建并立即生效。`
      });
      setConfirmSave(false);
      setEditingPlan(null);
      setEditingVersion(null);
      setForm(null);
      await Promise.all([plans.reload(), versions.reload()]);
    } catch (cause) {
      notify({ tone: 'danger', title: '保存套餐失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const disablePlan = async () => {
    if (!pendingDisable) return;
    setBusy(true);
    try {
      await request(`/api/ops/plans/${pendingDisable.id}/disable`, { method: 'POST', body: JSON.stringify({}) }, token);
      notify({ tone: 'success', title: '套餐已停用', message: `${pendingDisable.name} 已停止签约。` });
      setPendingDisable(null);
      await plans.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '停用套餐失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="Coding Plan"
        description="管理订阅制编码套餐。编辑保存后创建新版本，无需审批，立即生效。"
        meta={<span className="ops-count-badge tabular">{codingPlans.length} 个套餐 · {codingVersions.length} 个版本</span>}
        actions={<Button compact onClick={() => { void plans.reload(); void versions.reload(); }}><Icon name="refresh" size={14} />刷新</Button>}
      />

      <div className="ops-tabs" role="tablist">
        <button type="button" role="tab" aria-selected={tab === 'plans'} className={tab === 'plans' ? 'active' : ''} onClick={() => setTab('plans')}>套餐列表 <span>{codingPlans.length}</span></button>
        <button type="button" role="tab" aria-selected={tab === 'history'} className={tab === 'history' ? 'active' : ''} onClick={() => setTab('history')}>版本记录 <span>{codingVersions.length}</span></button>
      </div>

      {tab === 'plans' && (
        <Panel title="套餐列表" description="当前生效版本下的套餐目录。">
          {(plans.loading && !plans.data) || (versions.loading && !versions.data) ? <LoadingRows columns={8} /> : plans.error ? <ErrorState message={plans.error} onRetry={plans.reload} /> : versions.error ? <ErrorState message={versions.error} onRetry={versions.reload} /> : codingPlans.length === 0 ? (
            <EmptyState title="暂无 Coding Plan" description="创建 Coding Plan 后将在此展示套餐目录。" />
          ) : (
            <TableShell footer={<><span>{codingPlans.length} 个套餐</span><span>保存编辑将立即生成新版本</span></>}>
              <table className="ops-table ops-plan-table">
                <thead>
                  <tr>
                    <th>编码</th>
                    <th>名称</th>
                    <th>级别 / 周期</th>
                    <th>席位权益</th>
                    <th>限流</th>
                    <th>当前版本</th>
                    <th>状态</th>
                    <th className="action-col">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {codingPlans.map(plan => {
                    const version = activeVersionByPlanID.get(plan.id) ??
                      codingVersions.find(item => item.plan_id === plan.id && item.version_no === plan.current_version_no);
                    return (
                      <tr key={plan.id}>
                        <td className="ops-code">{plan.code}</td>
                        <td><strong>{plan.name}</strong><span className="ops-subline">{plan.description || '—'}</span></td>
                        <td>{version ? `${tierLabels[version.tier] ?? version.tier} · ${periodLabels[version.period_type] ?? version.period_type}` : '—'}</td>
                        <td>{seatSummary(version)}</td>
                        <td>{rateSummary(version)}</td>
                        <td className="numeric tabular">v{plan.current_version_no}</td>
                        <td><StatusTag status={plan.status === 'active' ? 'success' : 'danger'} label={plan.status === 'active' ? '启用' : '停用'} /></td>
                        <td className="action-col">
                          <div className="ops-row-actions">
                            <Button compact tone="ghost" disabled={!canEdit || !version} onClick={() => openEdit(plan)}>编辑</Button>
                            <Button compact tone="danger" disabled={!canDisable || plan.status !== 'active'} onClick={() => setPendingDisable(plan)}>停用</Button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      )}

      {tab === 'history' && (
        <Panel
          title="版本记录"
          description="所有 Coding Plan 套餐的版本更迭记录。"
          actions={<SearchInput value={historySearch} onChange={setHistorySearch} placeholder="搜索套餐编码" />}
        >
          {versions.loading && !versions.data ? <LoadingRows columns={9} /> : versions.error ? <ErrorState message={versions.error} onRetry={versions.reload} /> : filteredVersions.length === 0 ? (
            <EmptyState title="没有匹配的版本记录" description="修改搜索词，或保存一次套餐编辑生成新版本。" />
          ) : (
            <TableShell footer={<span>显示 {filteredVersions.length} / {codingVersions.length} 条版本记录</span>}>
              <table className="ops-table ops-plan-history-table">
                <thead>
                  <tr>
                    <th>套餐编码</th>
                    <th>套餐名称</th>
                    <th>版本</th>
                    <th>席位权益</th>
                    <th>限流</th>
                    <th>变更时间</th>
                    <th>变更人</th>
                    <th>变更原因</th>
                    <th>状态</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredVersions.map(item => (
                    <tr key={item.id}>
                      <td className="ops-code">{item.plan_code}</td>
                      <td><strong>{item.plan_name}</strong></td>
                      <td className="numeric tabular">v{item.version_no}</td>
                      <td>{seatSummary(item)}</td>
                      <td>{rateSummary(item)}</td>
                      <td className="muted tabular">{formatDateTime(item.created_at, true)}</td>
                      <td>{item.created_by_name || '—'}</td>
                      <td className="muted" title={item.reason}>{item.reason || '—'}</td>
                      <td><StatusTag status={item.status === 'active' ? 'success' : item.status === 'retired' ? 'neutral' : 'warning'} label={statusLabels[item.status] ?? item.status} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      )}

      <Modal
        className="ops-plan-editor-modal"
        open={Boolean(editingPlan && editingVersion && form)}
        title={editingPlan ? `编辑 ${editingPlan.name}` : '编辑套餐'}
        description={editingPlan ? `${editingPlan.code} · 当前版本 v${editingPlan.current_version_no} · 保存后创建新版本并立即生效，无需审批` : '保存后创建新版本并立即生效，无需审批'}
        width={920}
        onClose={() => { setEditingPlan(null); setEditingVersion(null); setForm(null); }}
        footer={<>
          <span className="ops-plan-editor-note">新版本自动归档旧版本，并写入审计日志</span>
          <div className="ops-plan-editor-actions">
            <Button compact onClick={() => { setEditingPlan(null); setEditingVersion(null); setForm(null); }} disabled={busy}>取消</Button>
            <Button compact tone="primary" disabled={busy || !form?.reason.trim()} onClick={() => setConfirmSave(true)}>保存</Button>
          </div>
        </>}
      >
        {form && editingPlan && (
          <div className="ops-plan-editor">
            <section className="ops-editor-section">
              <div className="ops-editor-section-head">
                <div><h3>基础信息</h3><p>套餐级别、周期与模型范围</p></div>
                <span className="ops-editor-badge">v{editingPlan.current_version_no}</span>
              </div>
              <div className="ops-editor-grid">
                <label className="ops-field"><span>套餐级别</span>
                  <select value={form.tier} onChange={event => setForm(value => value ? { ...value, tier: event.target.value } : value)}>
                    {Object.entries(tierLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </select>
                </label>
                <label className="ops-field"><span>计费周期</span>
                  <select value={form.period_type} onChange={event => setForm(value => value ? { ...value, period_type: event.target.value } : value)}>
                    {Object.entries(periodLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </select>
                </label>
                <label className="ops-field"><span>有效期（天，可选）</span>
                  <input type="number" min={1} value={form.validity_days} onChange={event => setForm(value => value ? { ...value, validity_days: event.target.value } : value)} />
                </label>
                <label className="ops-field"><span>套餐超额策略</span>
                  <select value={form.overflow_policy} onChange={event => setForm(value => value ? { ...value, overflow_policy: event.target.value } : value)}>
                    {Object.entries(overflowLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </select>
                </label>
                <label className="ops-field ops-editor-span-full"><span>模型范围（逗号分隔，空=全部）</span>
                  <input type="text" value={form.models} placeholder="gpt-4o-mini, gpt-4o" onChange={event => setForm(value => value ? { ...value, models: event.target.value } : value)} />
                </label>
              </div>
            </section>

            <section className="ops-editor-section">
              <div className="ops-editor-section-head">
                <div><h3>席位公平使用额度</h3><p>按席位在三个窗口内消耗，单位 Credits</p></div>
              </div>
              <div className="ops-editor-credits">
                <label className="ops-field"><span>5 小时窗口</span>
                  <input type="number" min={0} value={form.seat_five_hour_credits} onChange={event => setForm(value => value ? { ...value, seat_five_hour_credits: event.target.value } : value)} />
                  <small>滚动窗口内可用 Credits</small>
                </label>
                <label className="ops-field"><span>每周</span>
                  <input type="number" min={0} value={form.seat_weekly_credits} onChange={event => setForm(value => value ? { ...value, seat_weekly_credits: event.target.value } : value)} />
                  <small>每周可用 Credits</small>
                </label>
                <label className="ops-field"><span>每月</span>
                  <input type="number" min={0} value={form.seat_monthly_credits} onChange={event => setForm(value => value ? { ...value, seat_monthly_credits: event.target.value } : value)} />
                  <small>自然月可用 Credits</small>
                </label>
              </div>
            </section>

            <section className="ops-editor-section">
              <div className="ops-editor-section-head">
                <div><h3>席位限流与超额</h3><p>控制每个席位的请求速率与额度耗尽后的行为</p></div>
              </div>
              <div className="ops-editor-grid">
                <label className="ops-field"><span>席位 TPS</span><input type="number" min={0} value={form.seat_rate_limit_tps} onChange={event => setForm(value => value ? { ...value, seat_rate_limit_tps: event.target.value } : value)} /></label>
                <label className="ops-field"><span>席位 RPM</span><input type="number" min={0} value={form.seat_rate_limit_rpm} onChange={event => setForm(value => value ? { ...value, seat_rate_limit_rpm: event.target.value } : value)} /></label>
                <label className="ops-field"><span>席位 TPM</span><input type="number" min={0} value={form.seat_rate_limit_tpm} onChange={event => setForm(value => value ? { ...value, seat_rate_limit_tpm: event.target.value } : value)} /></label>
                <label className="ops-field"><span>席位并发</span><input type="number" min={0} value={form.seat_concurrency_limit} onChange={event => setForm(value => value ? { ...value, seat_concurrency_limit: event.target.value } : value)} /></label>
                <label className="ops-field ops-editor-span-full"><span>席位超额策略</span>
                  <select value={form.seat_overflow_policy} onChange={event => setForm(value => value ? { ...value, seat_overflow_policy: event.target.value } : value)}>
                    {Object.entries(overflowLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </select>
                </label>
              </div>
            </section>

            <section className="ops-editor-section">
              <div className="ops-editor-section-head">
                <div><h3>变更原因</h3><p>作为版本记录的可追溯说明</p></div>
              </div>
              <label className="ops-field">
                <input type="text" value={form.reason} placeholder="例如：上调 5 小时窗口额度以缓解高峰阻塞" onChange={event => setForm(value => value ? { ...value, reason: event.target.value } : value)} />
              </label>
            </section>
          </div>
        )}
      </Modal>

      <ConfirmDialog
        open={confirmSave}
        title="确认保存套餐"
        description="保存后将创建一个新的版本，不需要审批，新版本立即生效。"
        confirmLabel="确认保存"
        tone="primary"
        busy={busy}
        onClose={() => setConfirmSave(false)}
        onConfirm={() => { void saveVersion(); }}
      >
        {editingPlan && <div className="ops-impact-box"><span>操作对象</span><strong>{editingPlan.name} · {editingPlan.code}</strong></div>}
      </ConfirmDialog>

      <ConfirmDialog
        open={Boolean(pendingDisable)}
        title="停用套餐"
        description="确认执行当前操作？操作将写入审计日志。"
        confirmLabel="确认停用"
        tone="danger"
        busy={busy}
        onClose={() => setPendingDisable(null)}
        onConfirm={() => { void disablePlan(); }}
      >
        {pendingDisable && <div className="ops-impact-box"><span>操作对象</span><strong>{pendingDisable.name} · {pendingDisable.code}</strong></div>}
      </ConfirmDialog>
    </div>
  );
}
