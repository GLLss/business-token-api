import { useMemo, useRef, useState } from 'react';
import { request } from '../lib/api';
import {
  Button,
  DataPanel,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  MiniStats,
  PageHeader,
  Panel,
  SearchInput,
  Select,
  StatusTag,
  TableShell,
  formatCredits,
  formatDateTime,
  formatNumber,
  useOpsRequest,
  useToast
} from './components';
import {
  Button as SemiButton,
  Card,
  Col,
  Form,
  Modal,
  Row,
  SideSheet,
  Space,
  Spin,
  Table,
  Tag,
  Typography
} from '@douyinfe/semi-ui';
import { IconClose, IconPlus, IconSave } from '@douyinfe/semi-icons';
import '@douyinfe/semi-ui/dist/css/semi.min.css';
import type { ItemsResponse } from './types';

const { Text, Title } = Typography;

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
  seat_templates?: PlanVersionSeatTemplate[];
  status: string;
  created_by_name: string;
  approved_by_name: string;
  reason: string;
  created_at: string;
}

type PlanTab = 'plans' | 'history';
type PlanRow = PlanShell & { version?: PlanVersion };

interface CodingPlanForm {
  code?: string;
  name?: string;
  description?: string;
  tier: string;
  period_type: string;
  validity_days?: number;
  models?: string;
  seat_five_hour_credits: number;
  seat_weekly_credits: number;
  seat_monthly_credits: number;
  seat_rate_limit_tps: number;
  seat_rate_limit_rpm: number;
  seat_rate_limit_tpm: number;
  seat_concurrency_limit: number;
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
  const seat = version.seat_templates?.find(item => item.seat_type === 'coding_plan');
  return {
    tier: version.tier,
    period_type: version.period_type,
    validity_days: version.validity_days,
    models: version.models.join(', '),
    seat_five_hour_credits: seat?.five_hour_credits ?? 0,
    seat_weekly_credits: seat?.weekly_credits ?? 0,
    seat_monthly_credits: seat?.monthly_credits ?? 0,
    seat_rate_limit_tps: seat?.rate_limit_tps ?? 0,
    seat_rate_limit_rpm: seat?.rate_limit_rpm ?? 0,
    seat_rate_limit_tpm: seat?.rate_limit_tpm ?? 0,
    seat_concurrency_limit: seat?.concurrency_limit ?? 0,
    seat_overflow_policy: seat?.overflow_policy ?? 'booster',
    reason: ''
  };
};

const createFormDefaults: CodingPlanForm = {
  code: '',
  name: '',
  description: '',
  tier: 'standard',
  period_type: 'monthly',
  models: '',
  seat_five_hour_credits: 100000,
  seat_weekly_credits: 500000,
  seat_monthly_credits: 2000000,
  seat_rate_limit_tps: 5,
  seat_rate_limit_rpm: 60,
  seat_rate_limit_tpm: 100000,
  seat_concurrency_limit: 10,
  seat_overflow_policy: 'booster',
  reason: ''
};

const selectOptions = (labels: Record<string, string>) =>
  Object.entries(labels).map(([value, label]) => ({ value, label }));


function seatSummary(version?: PlanVersion): string {
  const seat = version?.seat_templates?.find(item => item.seat_type === 'coding_plan');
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
  const [planSearch, setPlanSearch] = useState('');
  const [historySearch, setHistorySearch] = useState('');
  const [editingPlan, setEditingPlan] = useState<PlanShell | null>(null);
  const [editingVersion, setEditingVersion] = useState<PlanVersion | null>(null);
  const [pendingForm, setPendingForm] = useState<CodingPlanForm | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmSave, setConfirmSave] = useState(false);
  const [pendingDisable, setPendingDisable] = useState<PlanShell | null>(null);
  const [editorOpen, setEditorOpen] = useState(false);
  const formApiRef = useRef<any>(null);
  const isCreating = !editingPlan;

  const formInitValues = useMemo(
    () => editingVersion ? versionToForm(editingVersion) : createFormDefaults,
    [editingVersion]
  );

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

  const planRows = useMemo(() => codingPlans.map(plan => ({
    ...plan,
    version: activeVersionByPlanID.get(plan.id) ??
      codingVersions.find(item => item.plan_id === plan.id && item.version_no === plan.current_version_no)
  })), [codingPlans, codingVersions, activeVersionByPlanID]);
  const filteredPlanRows = useMemo(() => {
    const query = planSearch.trim().toLowerCase();
    if (!query) return planRows;
    return planRows.filter(item => [item.code, item.name, item.description]
      .some(value => value.toLowerCase().includes(query)));
  }, [planRows, planSearch]);

  const openCreate = () => {
    setEditingPlan(null);
    setEditingVersion(null);
    setEditorOpen(true);
  };

  const openEdit = (plan: PlanShell) => {
    const version = activeVersionByPlanID.get(plan.id) ??
      codingVersions.find(item => item.plan_id === plan.id && item.version_no === plan.current_version_no);
    if (!version) {
      notify({ tone: 'neutral', title: '暂不可编辑', message: '未找到该套餐的当前版本。' });
      return;
    }
    setEditingPlan(plan);
    setEditingVersion(version);
    setEditorOpen(true);
  };

  const openEditFromVersion = (version: PlanVersion) => {
    const plan = codingPlans.find(item => item.id === version.plan_id);
    if (!plan) {
      notify({ tone: 'neutral', title: '暂不可编辑', message: '未找到该版本所属的套餐。' });
      return;
    }
    setEditingPlan(plan);
    setEditingVersion(version);
    setEditorOpen(true);
  };

  const closeEditor = () => {
    setEditingPlan(null);
    setEditingVersion(null);
    setPendingForm(null);
    setEditorOpen(false);
  };

  const handleFormSubmit = (values: CodingPlanForm) => {
    setPendingForm(values);
    setConfirmSave(true);
  };

  const saveVersion = async () => {
    const form = pendingForm;
    if (!form) return;
    if (isCreating && (!form.code?.trim() || !form.name?.trim())) {
      notify({ tone: 'neutral', title: '请完善套餐信息', message: '套餐编码和名称为必填项。' });
      setConfirmSave(false);
      return;
    }
    if (!Number(form.seat_monthly_credits)) {
      notify({ tone: 'neutral', title: '请配置席位月度额度', message: '席位月度 Credits 为必填项。' });
      setConfirmSave(false);
      return;
    }

    setBusy(true);
    try {
      const seat = editingVersion?.seat_templates?.find(item => item.seat_type === 'coding_plan');
      const payload = {
        billing_mode: 'coding_plan',
        tier: form.tier,
        price_cny_micro: isCreating ? 0 : editingVersion?.price_cny_micro ?? 0,
        period_type: form.period_type,
        validity_days: form.validity_days || undefined,
        base_credits: 0,
        balance_credits: 0,
        overflow_policy: isCreating ? 'booster' : editingVersion?.overflow_policy ?? 'booster',
        rate_limit_tps: Number(form.seat_rate_limit_tps),
        rate_limit_rpm: Number(form.seat_rate_limit_rpm),
        rate_limit_tpm: Number(form.seat_rate_limit_tpm),
        concurrency_limit: Number(form.seat_concurrency_limit),
        models: form.models ? form.models.split(/[,\s]+/).map(value => value.trim()).filter(Boolean) : [],
        seat_templates: [{
          seat_type: 'coding_plan',
          scene_ratio_selector: seat?.scene_ratio_selector ?? 'chat',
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
      };
      const result = isCreating
        ? await request<{ item: PlanVersion }>('/api/ops/plans', {
            method: 'POST',
            body: JSON.stringify({
              ...payload,
              code: form.code?.trim(),
              name: form.name?.trim(),
              description: form.description?.trim() || ''
            })
          }, token)
        : await request<{ item: PlanVersion }>(`/api/ops/plans/${editingPlan?.id}/versions`, {
            method: 'POST',
            body: JSON.stringify({ ...payload, plan_id: editingPlan?.id })
          }, token);
      notify({
        tone: 'success',
        title: isCreating ? '套餐已创建' : '新版本已生效',
        message: isCreating
          ? `${result.item.plan_name} 已创建，首个版本立即生效。`
          : `${result.item.plan_name} v${result.item.version_no} 已创建并立即生效。`
      });
      setConfirmSave(false);
      closeEditor();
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

  const planColumns: any[] = [
    { title: '编码', dataIndex: 'code', width: 130, render: (value: string) => <span className="plan-code">{value}</span> },
    { title: '名称', dataIndex: 'name', width: 175, render: (value: string, row: PlanRow) => (
        <div className="plan-name-cell"><strong>{value}</strong><span>{row.description || '—'}</span></div>
      ) },
    { title: '级别 / 周期', width: 120, render: (_: unknown, row: PlanRow) => row.version ? `${tierLabels[row.version.tier] ?? row.version.tier} · ${periodLabels[row.version.period_type] ?? row.version.period_type}` : '—' },
    { title: '席位权益', width: 210, render: (_: unknown, row: PlanRow) => seatSummary(row.version) },
    { title: '限流', width: 220, render: (_: unknown, row: PlanRow) => rateSummary(row.version) },
    { title: '当前版本', dataIndex: 'current_version_no', width: 80, render: (value: number) => <span className="plan-version">v{value}</span> },
    { title: '状态', dataIndex: 'status', width: 80, render: (value: string) => (
        <StatusTag status={value === 'active' ? 'success' : 'danger'} label={value === 'active' ? '启用' : '停用'} />
      ) },
    { title: '操作', dataIndex: 'actions', width: 120, fixed: 'right', align: 'right', render: (_: unknown, row: PlanRow) => (
        <Space>
          <SemiButton size="small" className="plan-row-action" disabled={!canEdit || !row.version} onClick={() => openEdit(row)}>编辑</SemiButton>
          <SemiButton size="small" className="plan-row-action plan-row-action-danger" disabled={!canDisable || row.status !== 'active'} onClick={() => setPendingDisable(row)}>停用</SemiButton>
        </Space>
      ) }
  ];

  const historyColumns: any[] = [
    { title: '套餐编码', dataIndex: 'plan_code', width: 180, render: (value: string) => <span className="plan-code">{value}</span> },
    { title: '套餐名称', dataIndex: 'plan_name', width: 220 },
    { title: '版本', dataIndex: 'version_no', width: 100, align: 'right', render: (value: number) => <span className="plan-version">v{value}</span> },
    { title: '席位权益', width: 240, render: (_: unknown, row: PlanVersion) => seatSummary(row) },
    { title: '限流', width: 240, render: (_: unknown, row: PlanVersion) => rateSummary(row) },
    { title: '变更时间', dataIndex: 'created_at', width: 160, render: (value: string) => <span className="plan-muted">{formatDateTime(value, true)}</span> },
    { title: '变更人', dataIndex: 'created_by_name', width: 130, render: (value?: string) => value || '—' },
    { title: '变更原因', dataIndex: 'reason', width: 260, ellipsis: true, render: (value?: string) => value || '—' },
    { title: '状态', dataIndex: 'status', width: 110, render: (value: string) => (
        <StatusTag status={value === 'active' ? 'success' : value === 'retired' ? 'neutral' : 'warning'} label={statusLabels[value] ?? value} />
      ) },
    { title: '操作', dataIndex: 'version_actions', width: 170, fixed: 'right', align: 'right', render: (_: unknown, row: PlanVersion) => (
        <SemiButton size="small" className="plan-row-action" disabled={!canEdit} onClick={() => openEditFromVersion(row)}>编辑生成新版本</SemiButton>
      ) }
  ];

  const tableLoading = (plans.loading && !plans.data) || (versions.loading && !versions.data);
  const activePlanCount = codingPlans.filter(item => item.status === 'active').length;
  const fairUsePlanCount = codingPlans.filter(plan => {
    const version = activeVersionByPlanID.get(plan.id);
    const seat = version?.seat_templates?.find(item => item.seat_type === 'coding_plan');
    return Boolean(seat && (seat.five_hour_credits > 0 || seat.weekly_credits > 0 || seat.monthly_credits > 0));
  }).length;

  return (
    <div className="gw-page ops-page coding-plan-page">
      <PageHeader
        title="Coding Plan"
        description="配置编码套餐的席位权益、周期额度与调用限流。"
        actions={<>
          <Button compact onClick={() => { void plans.reload(); void versions.reload(); }}><Icon name="refresh" size={14} />刷新</Button>
          <Button compact tone="primary" disabled={!canEdit} onClick={openCreate}><Icon name="plus" size={14} />新增套餐</Button>
        </>}
      />
      <MiniStats items={[
        { icon: 'organizations', value: codingPlans.length, label: '套餐数量' },
        { icon: 'check', value: activePlanCount, label: '当前在售' },
        { icon: 'timer', value: fairUsePlanCount, label: '三窗口公平使用' },
        { icon: 'binary', value: codingVersions.length, label: '版本记录' }
      ]} />
      <DataPanel>
        <div className="ops-tabs" role="tablist" aria-label="套餐列表与版本记录">
          <button type="button" role="tab" aria-selected={tab === 'plans'} className={tab === 'plans' ? 'active' : ''} onClick={() => setTab('plans')}>套餐列表</button>
          <button type="button" role="tab" aria-selected={tab === 'history'} className={tab === 'history' ? 'active' : ''} onClick={() => setTab('history')}>版本记录</button>
        </div>
        <div className="gw-toolbar">
          <SearchInput
            value={tab === 'plans' ? planSearch : historySearch}
            onChange={tab === 'plans' ? setPlanSearch : setHistorySearch}
            placeholder={tab === 'plans' ? '搜索编码或名称' : '搜索套餐编码'}
          />
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">
            {tab === 'plans' ? `${filteredPlanRows.length} 个套餐 · ${activePlanCount} 个在售` : `${filteredVersions.length} 条版本记录`}
          </span>
        </div>
        {tab === 'plans' ? (
          plans.error ? <div className="plan-console-error"><ErrorState message={plans.error} onRetry={plans.reload} /></div> :
            versions.error ? <div className="plan-console-error"><ErrorState message={versions.error} onRetry={versions.reload} /></div> :
              tableLoading ? <LoadingRows columns={8} /> : (
                <>
                  <Table
                    className="plan-console-table"
                    columns={planColumns}
                    dataSource={filteredPlanRows}
                    rowKey="id"
                    loading={tableLoading}
                    pagination={false}
                    scroll={{ x: 1135 }}
                    empty={<EmptyState title={planSearch ? '没有匹配的 Coding Plan' : '暂无 Coding Plan'} description={planSearch ? '调整套餐搜索条件。' : '点击右上角新增套餐，创建后立即生效。'} />}
                  />
                  <div className="gw-table-foot"><span>显示 {filteredPlanRows.length} / {codingPlans.length} 个套餐</span><span className="gw-page-size-note">每页 10 条</span><span>权益与版本变更全部写入审计</span></div>
                </>
              )
        ) : (
          versions.error ? <div className="plan-console-error"><ErrorState message={versions.error} onRetry={versions.reload} /></div> :
            tableLoading ? <LoadingRows columns={9} /> : (
              <>
                <Table
                  className="plan-console-table"
                  columns={historyColumns}
                  dataSource={filteredVersions}
                  rowKey="id"
                  loading={tableLoading}
                  pagination={false}
                  scroll={{ x: 1520 }}
                  empty={<EmptyState title="没有匹配的版本记录" description="修改搜索词，或保存一次套餐编辑生成新版本。" />}
                />
                <div className="gw-table-foot"><span>显示 {filteredVersions.length} / {codingVersions.length} 条版本记录</span><span className="gw-page-size-note">每页 10 条</span><span>历史版本不可修改</span></div>
              </>
            )
        )}
      </DataPanel>

      <SideSheet
        className="coding-plan-sheet"
        placement="right"
        width={720}
        visible={editorOpen}
        onCancel={closeEditor}
        closeIcon={null}
        bodyStyle={{ padding: 0 }}
        title={
          <Space>
            <Tag color="blue" shape="circle">{isCreating ? '新增' : '编辑'}</Tag>
            <Title heading={4} className="m-0">{isCreating ? '新建 Coding Plan' : editingPlan?.name}</Title>
          </Space>
        }
        footer={
          <div className="coding-plan-sheet-footer">
            <Space>
              <SemiButton theme="solid" icon={<IconSave />} loading={busy} onClick={() => formApiRef.current?.submitForm()}>
                提交
              </SemiButton>
              <SemiButton theme="light" type="primary" icon={<IconClose />} onClick={closeEditor}>
                取消
              </SemiButton>
            </Space>
          </div>
        }
      >
        <Spin spinning={busy}>
          <Form
            key={isCreating ? "create-coding-plan" : `edit-coding-plan-${editingVersion?.id}`}
            initValues={formInitValues}
            getFormApi={(api: any) => { formApiRef.current = api; }}
            onSubmit={handleFormSubmit}
          >
            <div className="coding-plan-form">
              <Card className="plan-form-card">
                <div className="plan-card-head">
                  <div>
                    <Text className="plan-card-title">基础信息</Text>
                    <div className="plan-card-desc">套餐标识、级别、周期与模型范围</div>
                  </div>
                </div>
                <Row gutter={16}>
                  <Col span={8}>
                    <Form.Input field="code" label="套餐编码" placeholder="例如 coding-pro" disabled={!isCreating} rules={[{ required: true, message: '请输入套餐编码' }]} style={{ width: '100%' }} />
                  </Col>
                  <Col span={8}>
                    <Form.Input field="name" label="套餐名称" placeholder="例如 Coding Plan 高级版" rules={[{ required: true, message: '请输入套餐名称' }]} style={{ width: '100%' }} />
                  </Col>
                  <Col span={8}>
                    <Form.Input field="description" label="套餐描述" placeholder="适合高频编码使用" showClear style={{ width: '100%' }} />
                  </Col>
                  <Col span={8}>
                    <Form.Select field="tier" label="套餐级别" optionList={selectOptions(tierLabels)} style={{ width: '100%' }} />
                  </Col>
                  <Col span={12}>
                    <Form.Select field="period_type" label="计费周期" optionList={selectOptions(periodLabels)} style={{ width: '100%' }} />
                  </Col>
                  <Col span={12}>
                    <Form.InputNumber field="validity_days" label="有效期（天，可选）" min={1} precision={0} style={{ width: '100%' }} placeholder="长期可不填" />
                  </Col>
                  <Col span={12}>
                    <Form.Input field="models" label="模型范围" placeholder="逗号分隔，空=全部" showClear style={{ width: '100%' }} />
                  </Col>
                </Row>
              </Card>

              <Card className="plan-form-card">
                <div className="plan-card-head">
                  <div>
                    <Text className="plan-card-title">公平使用额度</Text>
                    <div className="plan-card-desc">按席位分别在 5 小时、周、月窗口内消耗</div>
                  </div>
                </div>
                <Row gutter={16}>
                  <Col span={8}>
                    <Form.InputNumber field="seat_five_hour_credits" label="5 小时窗口" min={0} precision={0} suffix="Credits" style={{ width: '100%' }} extraText="滚动窗口" />
                  </Col>
                  <Col span={8}>
                    <Form.InputNumber field="seat_weekly_credits" label="每周" min={0} precision={0} suffix="Credits" style={{ width: '100%' }} extraText="自然周" />
                  </Col>
                  <Col span={8}>
                    <Form.InputNumber
                      field="seat_monthly_credits"
                      label="每月"
                      min={0}
                      precision={0}
                      suffix="Credits"
                      rules={[{ required: true, message: '席位月度 Credits 为必填项' }]}
                      style={{ width: '100%' }}
                      extraText="自然月"
                    />
                  </Col>
                </Row>
              </Card>

              <Card className="plan-form-card">
                <div className="plan-card-head">
                  <div>
                    <Text className="plan-card-title">席位限流</Text>
                    <div className="plan-card-desc">控制单个席位的请求速率与并发</div>
                  </div>
                </div>
                <Row gutter={16}>
                  <Col span={6}><Form.InputNumber field="seat_rate_limit_tps" label="TPS" min={0} precision={0} style={{ width: '100%' }} /></Col>
                  <Col span={6}><Form.InputNumber field="seat_rate_limit_rpm" label="RPM" min={0} precision={0} style={{ width: '100%' }} /></Col>
                  <Col span={6}><Form.InputNumber field="seat_rate_limit_tpm" label="TPM" min={0} precision={0} style={{ width: '100%' }} /></Col>
                  <Col span={6}><Form.InputNumber field="seat_concurrency_limit" label="并发" min={0} precision={0} style={{ width: '100%' }} /></Col>
                </Row>
              </Card>

              <Card className="plan-form-card">
                <div className="plan-card-head">
                  <div>
                    <Text className="plan-card-title">超额策略</Text>
                    <div className="plan-card-desc">额度耗尽后按席位策略继续处置</div>
                  </div>
                </div>
                <Row gutter={16}>
                  <Col span={24}>
                    <Form.Select field="seat_overflow_policy" label="席位超额策略" optionList={selectOptions(overflowLabels)} style={{ width: '100%' }} />
                  </Col>
                </Row>
              </Card>

              <Card className="plan-form-card">
                <div className="plan-card-head">
                  <div>
                    <Text className="plan-card-title">变更原因</Text>
                    <div className="plan-card-desc">作为版本记录的可追溯说明</div>
                  </div>
                </div>
                <Row gutter={16}>
                  <Col span={24}>
                    <Form.TextArea
                      field="reason"
                      label="变更原因"
                      placeholder="例如：上调 5 小时窗口额度以缓解高峰阻塞"
                      autosize={{ minRows: 3, maxRows: 5 }}
                      rules={[{ required: true, message: '请填写变更原因' }]}
                    />
                  </Col>
                </Row>
              </Card>
            </div>
          </Form>
        </Spin>
      </SideSheet>

      <Modal
        className="coding-plan-confirm-modal"
        title={isCreating ? "确认新增套餐" : "确认保存套餐"}
        visible={confirmSave}
        confirmLoading={busy}
        okText="确认保存"
        cancelText="取消"
        onOk={() => { void saveVersion(); }}
        onCancel={() => { setConfirmSave(false); setPendingForm(null); }}
      >
        <div className="coding-plan-confirm">
          <div className="coding-plan-confirm-badge">立即生效</div>
          <strong>{isCreating ? '保存后将创建套餐和首个版本，不需要审批。' : '保存后将创建一个新的版本，不需要审批。'}</strong>
          <p>新版本会自动归档旧版本，并写入审计日志。</p>
          <span>{isCreating ? `${formInitValues?.name || ''} · ${formInitValues?.code || ''}` : `${editingPlan?.name || ''} · ${editingPlan?.code || ''}`}</span>
        </div>
      </Modal>


      <Modal
        title="停用套餐"
        visible={Boolean(pendingDisable)}
        confirmLoading={busy}
        okText="确认停用"
        cancelText="取消"
        okButtonProps={{ type: 'danger', theme: 'solid' }}
        onOk={() => { void disablePlan(); }}
        onCancel={() => setPendingDisable(null)}
      >
        <div className="coding-plan-confirm">
          <strong>确认停用当前套餐？</strong>
          <p>操作将写入审计日志。</p>
          {pendingDisable && <span>{pendingDisable.name} · {pendingDisable.code}</span>}
        </div>
      </Modal>
    </div>
  );
}
