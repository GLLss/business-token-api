import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button, ConfirmDialog, EmptyState, ErrorState, Icon, LoadingRows, Modal, PageHeader, Panel,
  SearchInput, Select, StatusTag, TableShell, exportCSV, formatDateTime, useOpsRequest, useToast
} from './components';
import type { ItemsResponse } from './types';

type RatioTab = 'versions' | 'schedules' | 'calendars';

const dayLabels = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

export interface RatioVersion {
  id: number;
  version: string;
  scope_type: 'global' | 'model' | 'org' | 'plan' | 'seat' | 'scene' | 'ability';
  selector: string;
  org_id?: number;
  ratio_micro: number;
  status: 'draft' | 'approved' | 'active' | 'disabled' | 'rolled_back';
  effective_at: string;
  expires_at?: string;
  reason: string;
  remark: string;
  created_by?: number;
  created_by_name: string;
  approved_by?: number;
  approved_by_name: string;
  created_at: string;
}

type PendingAction =
  | { kind: 'approve' | 'publish' | 'disable' | 'rollback'; item: RatioVersion }
  | { kind: 'toggle-schedule'; item: RatioSchedule }
  | null;

export interface RatioSchedule {
  id: number;
  name: string;
  scope_type: 'global' | 'org';
  org_id?: number;
  org_name: string;
  scene: string;
  timezone: string;
  days_of_week: number[];
  start_time: string;
  end_time: string;
  priority: number;
  status: 'active' | 'disabled';
  calendar_ids: number[];
  calendar_names: string[];
  effective_at: string;
  expires_at?: string;
  created_at: string;
}

export interface HolidayCalendar {
  id: number;
  code: string;
  name: string;
  timezone: string;
  status: string;
  date_count: number;
  created_at: string;
}

export interface HolidayDate {
  calendar_id: number;
  date: string;
  day_type: 'holiday' | 'working_day';
  name: string;
}

const scopeLabels: Record<RatioVersion['scope_type'], string> = {
  global: '全局', model: '模型', org: '组织', plan: '套餐', seat: '席位', scene: '场景', ability: '能力'
};

const statusLabels: Record<RatioVersion['status'], string> = {
  draft: '待审批', approved: '已审批', active: '生效中', disabled: '已停用', rolled_back: '已回滚'
};

const ratioText = (value: number) => `×${(value / 1_000_000).toFixed(2)}`;

const scopeSelectorPlaceholder: Record<RatioVersion['scope_type'], string> = {
  global: '*', model: '例如 gpt-4o', org: '*', plan: '套餐编码（M3 后生效）',
  seat: '席位类型（M4 后生效）', scene: '场景标识（M2 后支持峰谷）', ability: '能力标识'
};

export default function OpsRatiosPage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [tab, setTab] = useState<RatioTab>('versions');
  const [search, setSearch] = useState('');
  const [scopeFilter, setScopeFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<PendingAction>(null);
  const [editingSchedule, setEditingSchedule] = useState<RatioSchedule | null>(null);
  const [showScheduleForm, setShowScheduleForm] = useState(false);
  const [form, setForm] = useState({
    scope_type: 'global' as RatioVersion['scope_type'],
    selector: '*',
    org_id: '',
    ratio: '1',
    effective_at: '',
    expires_at: '',
    reason: '',
    remark: ''
  });

  const ratios = useOpsRequest<ItemsResponse<RatioVersion>>('/api/ops/ratio-versions', token);
  const schedules = useOpsRequest<ItemsResponse<RatioSchedule>>(tab === 'schedules' ? '/api/ops/ratio-schedules' : null, token);
  const calendars = useOpsRequest<ItemsResponse<HolidayCalendar>>(tab === 'calendars' || showScheduleForm || Boolean(editingSchedule) ? '/api/ops/holiday-calendars' : null, token);
  const canManage = role === 'ops_super_admin' || role === 'ops_admin' || role === 'ops_finance_admin';
  const [scheduleForm, setScheduleForm] = useState({
    name: '', scope_type: 'global' as 'global' | 'org', org_id: '', scene: 'peak', timezone: 'Asia/Shanghai',
    days_of_week: [1, 2, 3, 4, 5], start_time: '09:00', end_time: '18:00', priority: '100', calendar_ids: [] as number[]
  });
  const [calendarForm, setCalendarForm] = useState({ code: '', name: '', timezone: 'Asia/Shanghai' });
  const [importText, setImportText] = useState('');
  const [selectedCalendar, setSelectedCalendar] = useState<HolidayCalendar | null>(null);
  const holidayDates = useOpsRequest<ItemsResponse<HolidayDate>>(
    tab === 'calendars' && selectedCalendar ? `/api/ops/holiday-calendars/${selectedCalendar.id}/dates` : null, token);

  const filtered = useMemo(() => {
    const query = search.toLowerCase().trim();
    return (ratios.data?.items ?? []).filter(item =>
      (!scopeFilter || item.scope_type === scopeFilter) &&
      (!statusFilter || item.status === statusFilter) &&
      (!query || [item.version, item.selector, item.reason, item.remark, item.created_by_name, item.approved_by_name]
        .some(value => value.toLowerCase().includes(query))));
  }, [ratios.data, search, scopeFilter, statusFilter]);

  const pendingApprovals = (ratios.data?.items ?? []).filter(item => item.status === 'draft').length;
  const activeRatios = (ratios.data?.items ?? []).filter(item => item.status === 'active').length;

  const changeScope = (scope: RatioVersion['scope_type']) => {
    setForm(value => ({
      ...value,
      scope_type: scope,
      selector: scope === 'global' ? '*' : '',
      org_id: scope === 'org' ? value.org_id : ''
    }));
  };

  const createRatio = async () => {
    const ratio = Number(form.ratio);
    if (!form.reason.trim() || !Number.isFinite(ratio) || ratio <= 0) {
      notify({ tone: 'neutral', title: '请完善倍率信息', message: '倍率必须大于 0，并填写变更原因。' });
      return;
    }
    if (form.scope_type === 'org' && !form.org_id) {
      notify({ tone: 'neutral', title: '请选择组织范围', message: '组织倍率必须填写组织 ID。' });
      return;
    }
    setBusy(true);
    try {
      await request('/api/ops/ratio-versions', {
        method: 'POST',
        body: JSON.stringify({
          scope_type: form.scope_type,
          selector: form.selector.trim() || '*',
          org_id: form.scope_type === 'org' ? Number(form.org_id) : undefined,
          ratio_micro: Math.round(ratio * 1_000_000),
          effective_at: form.effective_at ? new Date(form.effective_at).toISOString() : undefined,
          expires_at: form.expires_at ? new Date(form.expires_at).toISOString() : undefined,
          reason: form.reason.trim(),
          remark: form.remark.trim() || undefined
        })
      }, token);
      notify({ tone: 'success', title: '倍率版本已提交', message: '新版本已进入待审批状态，需另一账号审批。' });
      setShowCreate(false);
      setForm({ scope_type: 'global', selector: '*', org_id: '', ratio: '1', effective_at: '', expires_at: '', reason: '', remark: '' });
      await ratios.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '提交倍率版本失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const performAction = async () => {
    if (!pending) return;
    if (pending.kind === 'toggle-schedule') {
      await toggleSchedule(pending.item);
      return;
    }
    setBusy(true);
    try {
      await request(`/api/ops/ratio-versions/${pending.item.id}/${pending.kind}`, { method: 'POST', body: JSON.stringify({}) }, token);
      notify({ tone: 'success', title: '倍率版本已更新', message: `${pending.item.version} · ${pending.kind === 'approve' ? '已审批' : pending.kind === 'publish' ? '已发布生效' : pending.kind === 'disable' ? '已停用' : '已回滚'}` });
      setPending(null);
      await ratios.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '倍率操作失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const exportRatios = () => {
    exportCSV('operation-ratio-versions.csv', ['版本', '范围', '对象', '倍率', '状态', '生效时间', '失效时间', '提交人', '审批人', '原因'], filtered.map(item => [
      item.version, scopeLabels[item.scope_type], item.selector, item.ratio_micro / 1_000_000,
      statusLabels[item.status], item.effective_at, item.expires_at ?? '', item.created_by_name, item.approved_by_name, item.reason
    ]));
    notify({ tone: 'success', title: '倍率数据已导出' });
  };

  const submitSchedule = async (editing: boolean) => {
    const payload = {
      name: scheduleForm.name.trim(), scope_type: scheduleForm.scope_type,
      org_id: scheduleForm.scope_type === 'org' ? Number(scheduleForm.org_id) : undefined,
      scene: scheduleForm.scene.trim(), timezone: scheduleForm.timezone,
      days_of_week: scheduleForm.days_of_week, start_time: scheduleForm.start_time,
      end_time: scheduleForm.end_time, priority: Number(scheduleForm.priority),
      calendar_ids: scheduleForm.calendar_ids
    };
    if (!payload.name || !payload.scene || !scheduleForm.days_of_week.length || Number(scheduleForm.priority) <= 0) {
      notify({ tone: 'neutral', title: '请完善时段规则', message: '名称、场景、生效日和优先级都是必填项。' });
      return;
    }
    setBusy(true);
    try {
      await request(editing ? `/api/ops/ratio-schedules/${editingSchedule?.id}` : '/api/ops/ratio-schedules', {
        method: editing ? 'PATCH' : 'POST', body: JSON.stringify(payload)
      }, token);
      notify({ tone: 'success', title: editing ? '时段规则已更新' : '时段规则已创建', message: `${payload.name} · ${payload.scene}` });
      setEditingSchedule(null);
      setShowScheduleForm(false);
      setScheduleForm({ name: '', scope_type: 'global', org_id: '', scene: 'peak', timezone: 'Asia/Shanghai', days_of_week: [1, 2, 3, 4, 5], start_time: '09:00', end_time: '18:00', priority: '100', calendar_ids: [] });
      await schedules.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '保存时段规则失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const toggleSchedule = async (item: RatioSchedule) => {
    setBusy(true);
    try {
      await request(`/api/ops/ratio-schedules/${item.id}/status`, {
        method: 'POST', body: JSON.stringify({ status: item.status === 'active' ? 'disabled' : 'active' })
      }, token);
      notify({ tone: 'success', title: '时段规则已更新', message: `${item.name} 已${item.status === 'active' ? '停用' : '启用'}` });
      setPending(null);
      await schedules.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '更新时段规则失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const createCalendar = async () => {
    if (!calendarForm.code.trim() || !calendarForm.name.trim()) {
      notify({ tone: 'neutral', title: '请完善日历信息', message: '编码和名称都是必填项。' });
      return;
    }
    setBusy(true);
    try {
      await request('/api/ops/holiday-calendars', {
        method: 'POST', body: JSON.stringify({
          code: calendarForm.code.trim(), name: calendarForm.name.trim(), timezone: calendarForm.timezone
        })
      }, token);
      notify({ tone: 'success', title: '日历已创建', message: `${calendarForm.name} · ${calendarForm.code}` });
      setCalendarForm({ code: '', name: '', timezone: 'Asia/Shanghai' });
      await calendars.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '创建日历失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const importDates = async () => {
    if (!selectedCalendar) return;
    const dates: { date: string; day_type: string; name?: string }[] = [];
    for (const line of importText.split('\n')) {
      const trimmed = line.trim();
      if (!trimmed) continue;
      const [date, dayType, ...rest] = trimmed.split(/\s+/);
      if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) continue;
      dates.push({ date, day_type: dayType === 'working' || dayType === 'working_day' ? 'working_day' : 'holiday', name: rest.join(' ') || undefined });
    }
    if (!dates.length) {
      notify({ tone: 'neutral', title: '未解析到日期', message: '每行格式：2027-10-01 holiday 国庆节（或 working_day 调休）。' });
      return;
    }
    setBusy(true);
    try {
      const result = await request<{ imported: number }>(`/api/ops/holiday-calendars/${selectedCalendar.id}/dates`, {
        method: 'POST', body: JSON.stringify({ dates })
      }, token);
      notify({ tone: 'success', title: '节假日已导入', message: `共导入/更新 ${result.imported} 天。` });
      setImportText('');
      await holidayDates.reload();
      await calendars.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '导入节假日失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const deleteDate = async (date: string) => {
    if (!selectedCalendar) return;
    try {
      await request(`/api/ops/holiday-calendars/${selectedCalendar.id}/dates/${date}`, { method: 'DELETE' }, token);
      notify({ tone: 'success', title: '日期已删除', message: date });
      await holidayDates.reload();
      await calendars.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '删除日期失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    }
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="倍率管理"
        description="管理全局、模型、组织、套餐、席位、场景和能力倍率，发布后立即作用于后续请求。"
        meta={<span className="ops-count-badge tabular">{pendingApprovals} 待审批 · {activeRatios} 生效中</span>}
        actions={<>
          {tab === 'versions' && <Button compact onClick={exportRatios}><Icon name="download" size={14} />导出</Button>}
          <Button compact onClick={() => { void ratios.reload(); if (tab === 'schedules') void schedules.reload(); if (tab === 'calendars') void calendars.reload(); }}><Icon name="refresh" size={14} />刷新</Button>
          {canManage && tab === 'versions' && <Button compact tone="primary" onClick={() => setShowCreate(true)}><Icon name="plus" size={14} />新建倍率</Button>}
          {canManage && tab === 'schedules' && <Button compact tone="primary" onClick={() => { setEditingSchedule(null); setShowScheduleForm(true); setScheduleForm({ name: '', scope_type: 'global', org_id: '', scene: 'peak', timezone: 'Asia/Shanghai', days_of_week: [1, 2, 3, 4, 5], start_time: '09:00', end_time: '18:00', priority: '100', calendar_ids: [] }); }}><Icon name="plus" size={14} />新建时段</Button>}
        </>}
      />

      <div className="ops-summary-strip">
        <div><span>待审批版本</span><strong className="tabular">{pendingApprovals}</strong><small>需不同账号完成审批</small></div>
        <div><span>生效中版本</span><strong className="tabular">{activeRatios}</strong><small>网关按倍率连乘计费</small></div>
        <div><span>峰谷时段</span><strong className="tabular">{schedules.data?.items.filter(item => item.status === 'active').length ?? '—'}</strong><small>按请求时刻解析场景</small></div>
        <div><span>当前角色</span><strong>{canManage ? '可管理' : '只读'}</strong><small>全部操作写入审计</small></div>
      </div>

      <div className="ops-tabs" role="tablist">
        <button type="button" role="tab" aria-selected={tab === 'versions'} className={tab === 'versions' ? 'active' : ''} onClick={() => setTab('versions')}>倍率版本 <span>{ratios.data?.items.length ?? 0}</span></button>
        <button type="button" role="tab" aria-selected={tab === 'schedules'} className={tab === 'schedules' ? 'active' : ''} onClick={() => setTab('schedules')}>峰谷时段 <span>{schedules.data?.items.length ?? 0}</span></button>
        <button type="button" role="tab" aria-selected={tab === 'calendars'} className={tab === 'calendars' ? 'active' : ''} onClick={() => setTab('calendars')}>节假日日历 <span>{calendars.data?.items.length ?? 0}</span></button>
      </div>

      {tab === 'schedules' && (
        <Panel title="峰谷时段规则" description="按组织时区解析请求时刻，命中后选择场景倍率；跨午夜时段自动支持。">
          {schedules.loading && !schedules.data ? <LoadingRows columns={7} /> : schedules.error ? <ErrorState message={schedules.error} onRetry={schedules.reload} /> : !schedules.data?.items.length ? (
            <EmptyState title="暂无峰谷时段规则" description="创建时段规则后，网关会在请求时自动解析峰谷场景。" />
          ) : (
            <TableShell footer={<><span>{schedules.data.items.length} 条规则</span><span>规则数量越多解析开销越小，命中按优先级</span></>}>
              <table className="ops-table ops-compact-table">
                <thead><tr>
                  <th>名称</th><th>范围</th><th>场景</th><th>时区</th><th>生效日</th><th>时段</th>
                  <th className="numeric">优先级</th><th>关联日历</th><th>状态</th><th className="action-col">操作</th>
                </tr></thead>
                <tbody>{schedules.data.items.map(item => (
                  <tr key={item.id}>
                    <td><strong>{item.name}</strong><span className="ops-subline">#{item.id}</span></td>
                    <td>{item.scope_type === 'org' ? `组织 · ${item.org_name || item.org_id}` : '全局'}</td>
                    <td><strong>{item.scene}</strong></td>
                    <td>{item.timezone}</td>
                    <td>{item.days_of_week.map(day => dayLabels[day]).join(' / ')}</td>
                    <td className="tabular">{item.start_time} – {item.end_time}</td>
                    <td className="numeric tabular">{item.priority}</td>
                    <td>{item.calendar_names.length ? item.calendar_names.join('、') : '—'}</td>
                    <td><StatusTag status={item.status === 'active' ? 'success' : 'danger'} label={item.status === 'active' ? '启用' : '停用'} /></td>
                    <td className="action-col"><div className="ops-row-actions">
                      {canManage && <>
                        <button type="button" className="ops-row-action" onClick={() => {
                          setEditingSchedule(item);
                          setShowScheduleForm(true);
                          setScheduleForm({
                            name: item.name, scope_type: item.scope_type, org_id: item.org_id ? String(item.org_id) : '',
                            scene: item.scene, timezone: item.timezone, days_of_week: item.days_of_week,
                            start_time: item.start_time, end_time: item.end_time, priority: String(item.priority),
                            calendar_ids: item.calendar_ids
                          });
                        }}>编辑</button>
                        <button type="button" className={`ops-row-action${item.status === 'active' ? ' danger' : ''}`} onClick={() => setPending({ kind: 'toggle-schedule', item })}>
                          {item.status === 'active' ? '停用' : '启用'}
                        </button>
                      </>}
                      {!canManage && <span className="muted">只读</span>}
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      )}

      {tab === 'calendars' && (
        <div className="ops-dashboard-grid">
          <Panel title="节假日日历" description="维护法定节假日与调休工作日，供峰谷时段规则引用。">
            {canManage && <div className="ops-form-grid" style={{ marginBottom: 16 }}>
              <label className="ops-field"><span>编码</span><input type="text" value={calendarForm.code} placeholder="cn-2027" onChange={event => setCalendarForm(value => ({ ...value, code: event.target.value }))} /></label>
              <label className="ops-field"><span>名称</span><input type="text" value={calendarForm.name} placeholder="2027 中国法定节假日" onChange={event => setCalendarForm(value => ({ ...value, name: event.target.value }))} /></label>
              <label className="ops-field"><span>时区</span><input type="text" value={calendarForm.timezone} onChange={event => setCalendarForm(value => ({ ...value, timezone: event.target.value }))} /></label>
              <div className="ops-field"><span>&nbsp;</span><Button compact tone="primary" disabled={busy} onClick={createCalendar}>创建日历</Button></div>
            </div>}
            {calendars.loading && !calendars.data ? <LoadingRows columns={4} /> : calendars.error ? <ErrorState message={calendars.error} onRetry={calendars.reload} /> : !calendars.data?.items.length ? (
              <EmptyState title="暂无日历" description="先创建日历，再导入节假日日期。" />
            ) : (
              <TableShell footer={<><span>{calendars.data.items.length} 个日历</span><span>working_day 表示调休上班</span></>}>
                <table className="ops-table ops-compact-table">
                  <thead><tr><th>编码</th><th>名称</th><th>时区</th><th className="numeric">日期数</th><th className="action-col">操作</th></tr></thead>
                  <tbody>{calendars.data.items.map(item => (
                    <tr key={item.id} className={selectedCalendar?.id === item.id ? 'ops-row-selected' : ''}>
                      <td className="ops-code">{item.code}</td>
                      <td><strong>{item.name}</strong></td>
                      <td>{item.timezone}</td>
                      <td className="numeric tabular">{item.date_count}</td>
                      <td className="action-col"><button type="button" className="ops-row-action" onClick={() => setSelectedCalendar(item)}>管理日期</button></td>
                    </tr>
                  ))}</tbody>
                </table>
              </TableShell>
            )}
          </Panel>

          <Panel title={selectedCalendar ? `日期 · ${selectedCalendar.name}` : '日期明细'} description={selectedCalendar ? `${selectedCalendar.code} · ${selectedCalendar.date_count} 天` : '从左侧选择日历管理日期'}>
            {!selectedCalendar ? <EmptyState title="请选择日历" description="选择左侧日历后可批量导入节假日。" /> : (
              <>
                {canManage && <div style={{ marginBottom: 12 }}>
                  <label className="ops-field"><span>批量导入（每行：日期 类型 名称）</span>
                    <textarea className="ops-text-input" rows={5} value={importText} placeholder={'2027-10-01 holiday 国庆节\n2027-10-09 working_day 调休上班'} onChange={event => setImportText(event.target.value)} />
                  </label>
                  <div className="ops-form-actions"><Button compact tone="primary" disabled={busy} onClick={importDates}>导入日期</Button></div>
                </div>}
                {holidayDates.loading && !holidayDates.data ? <LoadingRows columns={3} /> : holidayDates.error ? <ErrorState message={holidayDates.error} onRetry={holidayDates.reload} /> : !holidayDates.data?.items.length ? (
                  <EmptyState title="暂无日期" description="使用左侧文本框批量导入节假日。" />
                ) : (
                  <TableShell footer={<span>{holidayDates.data.items.length} 天</span>}>
                    <table className="ops-table ops-compact-table">
                      <thead><tr><th>日期</th><th>类型</th><th>名称</th><th className="action-col">操作</th></tr></thead>
                      <tbody>{holidayDates.data.items.map(item => (
                        <tr key={item.date}>
                          <td className="tabular">{item.date}</td>
                          <td><StatusTag status={item.day_type === 'holiday' ? 'warning' : 'success'} label={item.day_type === 'holiday' ? '节假日' : '调休上班'} /></td>
                          <td>{item.name || '—'}</td>
                          <td className="action-col">{canManage && <button type="button" className="ops-row-action danger" onClick={() => void deleteDate(item.date)}>删除</button>}</td>
                        </tr>
                      ))}</tbody>
                    </table>
                  </TableShell>
                )}
              </>
            )}
          </Panel>
        </div>
      )}

      {tab === 'versions' && (
      <Panel
        title="倍率版本"
        description="每次请求会冻结当时的倍率快照，调价不追溯历史账单。"
        actions={<div className="ops-inline-filters">
          <SearchInput value={search} onChange={setSearch} placeholder="搜索版本 / 对象 / 原因" />
          <Select value={scopeFilter} onChange={setScopeFilter} label="范围">
            <option value="">全部范围</option>
            {(Object.keys(scopeLabels) as RatioVersion['scope_type'][]).map(scope => <option key={scope} value={scope}>{scopeLabels[scope]}</option>)}
          </Select>
          <Select value={statusFilter} onChange={setStatusFilter} label="状态">
            <option value="">全部状态</option>
            {(Object.keys(statusLabels) as RatioVersion['status'][]).map(status => <option key={status} value={status}>{statusLabels[status]}</option>)}
          </Select>
        </div>}
      >
        {ratios.loading && !ratios.data ? <LoadingRows columns={8} /> : ratios.error ? <ErrorState message={ratios.error} onRetry={ratios.reload} /> : filtered.length === 0 ? (
          <EmptyState title="暂无倍率版本" description="创建倍率版本后，可在这里完成审批、发布与回滚。" />
        ) : (
          <TableShell footer={<><span>{filtered.length} 个倍率版本</span><span>提交、审批、发布与回滚全部写入审计</span></>}>
            <table className="ops-table ops-compact-table">
              <thead><tr>
                <th>版本</th><th>范围</th><th>对象</th><th className="numeric">倍率</th><th>状态</th>
                <th>生效 / 失效</th><th>提交 / 审批</th><th>变更原因</th><th className="action-col">操作</th>
              </tr></thead>
              <tbody>{filtered.map(item => (
                <tr key={item.id}>
                  <td className="ops-code"><strong>{item.version}</strong><span className="ops-subline">#{item.id}</span></td>
                  <td>{scopeLabels[item.scope_type]}</td>
                  <td><strong>{item.selector}</strong>{item.org_id ? <span className="ops-subline">组织 #{item.org_id}</span> : null}</td>
                  <td className="numeric tabular">{ratioText(item.ratio_micro)}</td>
                  <td><StatusTag status={item.status === 'active' ? 'success' : item.status === 'approved' ? 'warning' : item.status === 'draft' ? 'neutral' : 'danger'} label={statusLabels[item.status]} /></td>
                  <td className="muted tabular">{formatDateTime(item.effective_at)}{item.expires_at ? ` → ${formatDateTime(item.expires_at)}` : ' → 长期'}</td>
                  <td className="muted">{item.created_by_name || '—'} / {item.approved_by_name || '—'}</td>
                  <td className="muted" title={item.reason}>{item.reason || '—'}</td>
                  <td className="action-col"><div className="ops-row-actions">
                    {canManage && item.status === 'draft' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'approve', item })}>审批</button>}
                    {canManage && item.status === 'approved' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'publish', item })}>发布</button>}
                    {canManage && item.status === 'active' && <>
                      <button type="button" className="ops-row-action danger" onClick={() => setPending({ kind: 'disable', item })}>停用</button>
                      <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'rollback', item })}>回滚</button>
                    </>}
                    {!canManage || !['draft', 'approved', 'active'].includes(item.status) ? <span className="muted">—</span> : null}
                  </div></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </Panel>
      )}

      <Modal
        open={showCreate}
        title="新建倍率版本"
        description="提交后进入待审批状态，审批并发布后才开始计费。"
        width={720}
        onClose={() => setShowCreate(false)}
        footer={<>
          <Button compact onClick={() => setShowCreate(false)} disabled={busy}>取消</Button>
          <Button compact tone="primary" disabled={busy || !form.reason.trim() || Number(form.ratio) <= 0} onClick={createRatio}>提交版本</Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>作用范围</span>
            <select value={form.scope_type} onChange={event => changeScope(event.target.value as RatioVersion['scope_type'])}>
              {(Object.keys(scopeLabels) as RatioVersion['scope_type'][]).map(scope => <option key={scope} value={scope}>{scopeLabels[scope]}</option>)}
            </select>
          </label>
          <label className="ops-field"><span>对象标识</span>
            <input
              type="text" value={form.scope_type === 'global' ? '*' : form.selector}
              disabled={form.scope_type === 'global'}
              placeholder={scopeSelectorPlaceholder[form.scope_type]}
              onChange={event => setForm(value => ({ ...value, selector: event.target.value }))}
            />
          </label>
          <label className="ops-field"><span>组织 ID</span>
            <input
              type="number" min={1} value={form.org_id}
              disabled={form.scope_type !== 'org'}
              placeholder={form.scope_type === 'org' ? '填写组织 ID' : '仅组织范围可用'}
              onChange={event => setForm(value => ({ ...value, org_id: event.target.value }))}
            />
          </label>
          <label className="ops-field"><span>倍率</span>
            <input type="number" min={0.01} step={0.01} value={form.ratio} onChange={event => setForm(value => ({ ...value, ratio: event.target.value }))} />
          </label>
          <label className="ops-field"><span>生效时间（可选）</span>
            <input type="datetime-local" value={form.effective_at} onChange={event => setForm(value => ({ ...value, effective_at: event.target.value }))} />
          </label>
          <label className="ops-field"><span>失效时间（可选）</span>
            <input type="datetime-local" value={form.expires_at} onChange={event => setForm(value => ({ ...value, expires_at: event.target.value }))} />
          </label>
          <label className="ops-field ops-form-grid single"><span>变更原因</span>
            <input type="text" value={form.reason} placeholder="例如：重点客户 0.9 倍折扣" onChange={event => setForm(value => ({ ...value, reason: event.target.value }))} />
          </label>
          <label className="ops-field ops-form-grid single"><span>备注（可选）</span>
            <input type="text" value={form.remark} placeholder="审批参考信息" onChange={event => setForm(value => ({ ...value, remark: event.target.value }))} />
          </label>
        </div>
        <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>审批与生效</strong><p>提交人不能审批自己提交的版本；发布后立即影响后续请求，历史账单保持原快照。</p></div></div>
      </Modal>

      <Modal
        open={showScheduleForm || Boolean(editingSchedule)}
        title={editingSchedule ? '编辑峰谷时段' : '新建峰谷时段'}
        description="网关按规则时区解析请求时刻，命中后套用对应场景倍率。"
        width={720}
        onClose={() => { setShowScheduleForm(false); setEditingSchedule(null); }}
        footer={<>
          <Button compact onClick={() => { setShowScheduleForm(false); setEditingSchedule(null); }} disabled={busy}>取消</Button>
          <Button compact tone="primary" disabled={busy || !scheduleForm.name.trim() || !scheduleForm.scene.trim()} onClick={() => void submitSchedule(Boolean(editingSchedule))}>
            {editingSchedule ? '保存规则' : '创建规则'}
          </Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>规则名称</span><input type="text" value={scheduleForm.name} placeholder="工作日高峰" onChange={event => setScheduleForm(value => ({ ...value, name: event.target.value }))} /></label>
          <label className="ops-field"><span>作用范围</span>
            <select value={scheduleForm.scope_type} onChange={event => setScheduleForm(value => ({ ...value, scope_type: event.target.value as 'global' | 'org', org_id: event.target.value === 'org' ? value.org_id : '' }))}>
              <option value="global">全局</option><option value="org">组织专属</option>
            </select>
          </label>
          <label className="ops-field"><span>组织 ID</span>
            <input type="number" min={1} value={scheduleForm.org_id} disabled={scheduleForm.scope_type !== 'org'} placeholder={scheduleForm.scope_type === 'org' ? '填写组织 ID' : '仅组织范围可用'} onChange={event => setScheduleForm(value => ({ ...value, org_id: event.target.value }))} />
          </label>
          <label className="ops-field"><span>场景标识</span><input type="text" value={scheduleForm.scene} placeholder="peak / off_peak / weekend" onChange={event => setScheduleForm(value => ({ ...value, scene: event.target.value }))} /></label>
          <label className="ops-field"><span>时区</span><input type="text" value={scheduleForm.timezone} onChange={event => setScheduleForm(value => ({ ...value, timezone: event.target.value }))} /></label>
          <label className="ops-field"><span>优先级（小者优先）</span><input type="number" min={1} value={scheduleForm.priority} onChange={event => setScheduleForm(value => ({ ...value, priority: event.target.value }))} /></label>
          <label className="ops-field"><span>开始时间</span><input type="time" value={scheduleForm.start_time} onChange={event => setScheduleForm(value => ({ ...value, start_time: event.target.value }))} /></label>
          <label className="ops-field"><span>结束时间</span><input type="time" value={scheduleForm.end_time} onChange={event => setScheduleForm(value => ({ ...value, end_time: event.target.value }))} /></label>
        </div>
        <div className="ops-field" style={{ margin: '12px 0' }}>
          <span>生效日（周几）</span>
          <div className="ops-checkbox-row">
            {dayLabels.map((label, index) => (
              <label key={label}>
                <input
                  type="checkbox"
                  checked={scheduleForm.days_of_week.includes(index)}
                  onChange={event => setScheduleForm(value => ({
                    ...value,
                    days_of_week: event.target.checked
                      ? [...value.days_of_week, index].sort((a, b) => a - b)
                      : value.days_of_week.filter(day => day !== index)
                  }))}
                />
                {label}
              </label>
            ))}
          </div>
        </div>
        {(calendars.data?.items.length ?? 0) > 0 && (
          <div className="ops-field">
            <span>关联节假日日历（勾选后仅在节假日生效）</span>
            <div className="ops-checkbox-row">
              {calendars.data?.items.map(calendar => (
                <label key={calendar.id}>
                  <input
                    type="checkbox"
                    checked={scheduleForm.calendar_ids.includes(calendar.id)}
                    onChange={event => setScheduleForm(value => ({
                      ...value,
                      calendar_ids: event.target.checked
                        ? [...value.calendar_ids, calendar.id]
                        : value.calendar_ids.filter(id => id !== calendar.id)
                    }))}
                  />
                  {calendar.name}
                </label>
              ))}
            </div>
          </div>
        )}
        <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>跨午夜时段</strong><p>结束时间小于开始时间时按跨午夜处理（如 22:00–06:00）。绑定日历后规则只在节假日生效。</p></div></div>
      </Modal>

      <ConfirmDialog
        open={Boolean(pending)}
        title={pending?.kind === 'publish' ? '发布倍率版本' : pending?.kind === 'disable' ? '停用倍率版本' : pending?.kind === 'rollback' ? '回滚倍率版本' : '审批倍率版本'}
        description={pending?.kind === 'publish'
          ? '发布后同一范围只保留一个生效版本，旧版本自动停用。此操作立即影响后续请求计费。'
          : pending?.kind === 'disable'
            ? '停用后该倍率不再参与计费，需发布新版本才能恢复。'
            : pending?.kind === 'rollback'
              ? '回滚会停用当前版本并恢复最近一个历史版本，仅影响后续请求。'
              : '审批后版本进入待发布状态，仍需发布才会生效。'}
        confirmLabel={pending?.kind === 'approve' ? '确认审批' : pending?.kind === 'publish' ? '确认发布' : pending?.kind === 'disable' ? '确认停用' : '确认回滚'}
        tone={pending?.kind === 'disable' ? 'danger' : 'primary'}
        busy={busy}
        onClose={() => setPending(null)}
        onConfirm={() => { void performAction(); }}
      >
        {pending && (pending.kind === 'toggle-schedule'
          ? <div className="ops-impact-box">
              <span>操作对象</span>
              <strong>{pending.item.name} · {pending.item.scene} · {pending.item.start_time}–{pending.item.end_time}</strong>
              <p>确认{pending.item.status === 'active' ? '停用' : '启用'}该时段规则？仅影响后续请求的倍率场景解析。</p>
            </div>
          : <div className="ops-impact-box">
              <span>操作对象</span>
              <strong>{pending.item.version} · {scopeLabels[pending.item.scope_type]} {pending.item.selector} · {ratioText(pending.item.ratio_micro)}</strong>
              <p>{pending.item.reason || '无变更原因'}</p>
            </div>)}
      </ConfirmDialog>
    </div>
  );
}
