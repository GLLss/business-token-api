import { useMemo, useState, type CSSProperties } from 'react';
import { request } from '../lib/api';
import {
  Button,
  ConfirmDialog,
  DataPanel,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  Modal,
  PageHeader,
  SearchInput,
  Segmented,
  Select,
  Switch,
  TableShell,
  useOpsRequest,
  useToast
} from './components';
import type { ItemsResponse } from './types';

type DateMode = 'forever' | 'range';

interface RatioVersion {
  id: number;
  ratio_micro: number;
  status: string;
  scope_type: 'global' | 'model' | 'org' | 'plan' | 'seat' | 'scene' | 'ability';
  selector: string;
  effective_at: string;
  expires_at?: string;
}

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

interface ScheduleForm {
  name: string;
  scope_type: 'global' | 'org';
  org_id: string;
  scene: string;
  timezone: string;
  days_of_week: number[];
  start_time: string;
  end_time: string;
  priority: string;
  effective_mode: DateMode;
  effective_date: string;
  expires_date: string;
}

const dayLabels = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

const dateInputValue = (value: string | Date) => {
  const date = value instanceof Date ? value : new Date(value);
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
};

const defaultForm = (): ScheduleForm => ({
  name: '',
  scope_type: 'global',
  org_id: '',
  scene: 'peak',
  timezone: 'Asia/Shanghai',
  days_of_week: [1, 2, 3, 4, 5],
  start_time: '09:00',
  end_time: '18:00',
  priority: '100',
  effective_mode: 'forever',
  effective_date: dateInputValue(new Date()),
  expires_date: ''
});

const formatDays = (days: number[]) => {
  const sorted = [...days].sort((left, right) => left - right);
  if (sorted.length === 7) return '每天';
  if (sorted.join(',') === '1,2,3,4,5') return '周一至周五';
  if (sorted.join(',') === '0,6') return '周末';
  return sorted.map(day => dayLabels[day]).join('、');
};

const timeText = (value: string) => value.slice(0, 5);

const formatEffectiveRange = (effectiveAt: string, expiresAt?: string) => {
  if (!expiresAt) return '长期有效';
  return `${dateInputValue(effectiveAt)} 至 ${dateInputValue(expiresAt)}`;
};

export default function OpsRatiosPage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [showForm, setShowForm] = useState(false);
  const [editingSchedule, setEditingSchedule] = useState<RatioSchedule | null>(null);
  const [scheduleForm, setScheduleForm] = useState<ScheduleForm>(defaultForm);
  const [pendingToggle, setPendingToggle] = useState<RatioSchedule | null>(null);
  const [busy, setBusy] = useState(false);

  const schedules = useOpsRequest<ItemsResponse<RatioSchedule>>('/api/ops/ratio-schedules', token);
  const ratios = useOpsRequest<ItemsResponse<RatioVersion>>('/api/ops/ratio-versions', token);
  const canManage = role === 'ops_super_admin' || role === 'ops_admin' || role === 'ops_finance_admin';

  const activeRatios = useMemo(() => (ratios.data?.items ?? []).filter(item => item.status === 'active'), [ratios.data]);

  const activityRows = useMemo(() => {
    const query = search.trim().toLowerCase();
    return (schedules.data?.items ?? []).filter(item => {
      const queryMatch = !query || [item.name, item.scene, item.org_name, ...item.calendar_names]
        .some(value => value.toLowerCase().includes(query));
      return queryMatch && (!statusFilter || item.status === statusFilter);
    });
  }, [schedules.data, search, statusFilter]);

  const rateFor = (schedule: RatioSchedule) => {
    const sceneRatio = activeRatios.find(item => item.scope_type === 'scene' && item.selector === schedule.scene);
    const globalRatio = activeRatios.find(item => item.scope_type === 'global' && item.selector === '*');
    return (sceneRatio ?? globalRatio)?.ratio_micro ?? 1_000_000;
  };

  const activeSchedules = (schedules.data?.items ?? []).filter(item => item.status === 'active').length;

  const openCreate = () => {
    setEditingSchedule(null);
    setScheduleForm(defaultForm());
    setShowForm(true);
  };

  const openEdit = (item: RatioSchedule) => {
    setEditingSchedule(item);
    setScheduleForm({
      name: item.name,
      scope_type: item.scope_type,
      org_id: item.org_id ? String(item.org_id) : '',
      scene: item.scene,
      timezone: item.timezone,
      days_of_week: item.days_of_week,
      start_time: timeText(item.start_time),
      end_time: timeText(item.end_time),
      priority: String(item.priority),
      effective_mode: item.expires_at ? 'range' : 'forever',
      effective_date: dateInputValue(item.effective_at),
      expires_date: item.expires_at ? dateInputValue(item.expires_at) : ''
    });
    setShowForm(true);
  };

  const submitSchedule = async () => {
    if (!scheduleForm.name.trim() || !scheduleForm.scene.trim() || !scheduleForm.days_of_week.length) {
      notify({ tone: 'neutral', title: '请完善策略信息', message: '策略名称、场景和适用星期都是必填项。' });
      return;
    }
    if (scheduleForm.scope_type === 'org' && !scheduleForm.org_id) {
      notify({ tone: 'neutral', title: '请填写组织 ID', message: '组织专属策略必须指定组织。' });
      return;
    }
    if (scheduleForm.effective_mode === 'range' && !scheduleForm.expires_date) {
      notify({ tone: 'neutral', title: '请选择结束日期', message: '时间段策略必须配置结束日期。' });
      return;
    }
    if (scheduleForm.effective_mode === 'range' && scheduleForm.expires_date < scheduleForm.effective_date) {
      notify({ tone: 'neutral', title: '生效日期不正确', message: '结束日期不能早于开始日期。' });
      return;
    }

    const effectiveAt = new Date(`${scheduleForm.effective_date}T00:00:00`).toISOString();
    const expiresAt = scheduleForm.effective_mode === 'range'
      ? new Date(`${scheduleForm.expires_date}T23:59:59`).toISOString()
      : null;
    const payload = {
      name: scheduleForm.name.trim(),
      scope_type: scheduleForm.scope_type,
      org_id: scheduleForm.scope_type === 'org' ? Number(scheduleForm.org_id) : undefined,
      scene: scheduleForm.scene.trim(),
      timezone: scheduleForm.timezone,
      days_of_week: scheduleForm.days_of_week,
      start_time: scheduleForm.start_time,
      end_time: scheduleForm.end_time,
      priority: Number(scheduleForm.priority),
      effective_at: effectiveAt,
      expires_at: expiresAt,
      calendar_ids: editingSchedule?.calendar_ids ?? []
    };

    setBusy(true);
    try {
      await request(editingSchedule ? `/api/ops/ratio-schedules/${editingSchedule.id}` : '/api/ops/ratio-schedules', {
        method: editingSchedule ? 'PATCH' : 'POST',
        body: JSON.stringify(payload)
      }, token);
      notify({
        tone: 'success',
        title: editingSchedule ? '活动策略已更新' : '活动策略已创建',
        message: `${payload.name} · ${formatDays(payload.days_of_week)} ${timeText(payload.start_time)}–${timeText(payload.end_time)}`
      });
      setShowForm(false);
      setEditingSchedule(null);
      await schedules.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '保存活动策略失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  const toggleStatus = async () => {
    if (!pendingToggle) return;
    setBusy(true);
    const next = pendingToggle.status === 'active' ? 'disabled' : 'active';
    try {
      await request(`/api/ops/ratio-schedules/${pendingToggle.id}/status`, {
        method: 'POST',
        body: JSON.stringify({ status: next })
      }, token);
      notify({
        tone: 'success',
        title: next === 'active' ? '活动策略已启用' : '活动策略已停用',
        message: pendingToggle.name
      });
      setPendingToggle(null);
      await schedules.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '更新策略状态失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="活动管理"
        description="配置节假日、工作日与峰谷时段的折扣率，按日期自动执行。"
        actions={<>
          <Button compact onClick={() => { void schedules.reload(); void ratios.reload(); }}>
            <Icon name="refresh" size={14} />刷新
          </Button>
          {canManage && <Button compact tone="primary" onClick={openCreate}><Icon name="plus" size={14} />新增策略</Button>}
        </>}
      />

      <div className="gw-activity-hero">
        <section className="gw-panel gw-time-panel" aria-labelledby="gw-time-title">
          <div className="gw-panel-head" style={{ padding: 0 }}>
            <div>
              <div className="gw-panel-title" id="gw-time-title">今日时段策略</div>
              <div className="gw-panel-subtitle">2026年12月9日 · 星期三</div>
            </div>
            <span className="gw-status-badge">工作日</span>
          </div>
          <div className="gw-time-bands" aria-label="今日 24 小时折扣时段">
            <div className="gw-time-band" style={{ flex: 9, '--band-color': 'var(--gw-mint)', '--band-ink': 'var(--gw-mint-ink)' } as CSSProperties}><span>低峰 80%</span></div>
            <div className="gw-time-band" style={{ flex: 9, '--band-color': 'var(--gw-lime)', '--band-ink': 'var(--gw-lime-ink)' } as CSSProperties}><span>峰时 100%</span></div>
            <div className="gw-time-band" style={{ flex: 6, '--band-color': 'var(--gw-amber-soft)', '--band-ink': 'var(--gw-amber-ink)' } as CSSProperties}><span>晚间 90%</span></div>
          </div>
          <div className="gw-time-axis"><span>00:00</span><span>06:00</span><span>12:00</span><span>18:00</span><span>24:00</span></div>
          <div className="gw-time-summary"><Icon name="activity" size={15} /> 当前有 {activeSchedules} 条活动策略生效，按请求所在组织时区自动匹配。</div>
        </section>
        <section className="gw-panel gw-policy-summary" aria-labelledby="gw-policy-title">
          <div className="gw-panel-title" id="gw-policy-title">生效规则</div>
          <div className="gw-policy-number">{activeSchedules}<small>条</small></div>
          <div className="gw-policy-caption">覆盖工作日、周末与法定节假日。折扣率继承当前生效的场景倍率。</div>
          <div className="gw-policy-chips"><span className="gw-policy-chip">工作日</span><span className="gw-policy-chip">峰谷</span><span className="gw-policy-chip">周末</span><span className="gw-policy-chip">长期</span></div>
        </section>
      </div>

      <DataPanel>
        <div className="gw-toolbar">
          <SearchInput value={search} onChange={setSearch} placeholder="搜索策略名称" />
          <Select value={statusFilter} onChange={setStatusFilter} label="策略状态">
            <option value="">全部状态</option>
            <option value="active">启用</option>
            <option value="disabled">停用</option>
          </Select>
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">{activityRows.length} 条策略 · {activeSchedules} 条生效</span>
        </div>

        {schedules.loading && !schedules.data ? <LoadingRows columns={7} /> : schedules.error ? (
          <ErrorState message={schedules.error} onRetry={schedules.reload} />
        ) : activityRows.length === 0 ? (
          <EmptyState title="暂无活动策略" description="创建策略后，可按日期和时段自动应用折扣率。" />
        ) : (
          <TableShell footer={<><span>显示 {activityRows.length} / {schedules.data?.items.length ?? 0} 条策略</span><span>折扣率来自当前生效的场景倍率</span></>}>
            <table className="gw-table ops-table">
              <thead>
                <tr>
                  <th>策略名称</th>
                  <th>适用时段</th>
                  <th>生效日期</th>
                  <th>折扣率</th>
                  <th>优先级</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {activityRows.map(item => (
                  <tr key={item.id}>
                    <td><strong>{item.name}</strong></td>
                    <td>{formatDays(item.days_of_week)} · {timeText(item.start_time)}–{timeText(item.end_time)}</td>
                    <td className="tabular">{formatEffectiveRange(item.effective_at, item.expires_at)}</td>
                    <td><span className="gw-rate">{Math.round(rateFor(item) / 10_000)}%</span></td>
                    <td className="tabular">{item.priority}</td>
                    <td>
                      <Switch
                        checked={item.status === 'active'}
                        disabled={!canManage}
                        label={`${item.name} 状态`}
                        onChange={() => setPendingToggle(item)}
                      />
                    </td>
                    <td>
                      <button type="button" className="gw-link-button" disabled={!canManage} onClick={() => openEdit(item)}>
                        编辑
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableShell>
        )}
      </DataPanel>

      <Modal
        open={showForm}
        title={editingSchedule ? '编辑活动策略' : '新增活动策略'}
        description="配置适用星期、每日时段和生效日期；折扣率继承对应场景的生效倍率。"
        width={760}
        onClose={() => { setShowForm(false); setEditingSchedule(null); }}
        footer={<>
          <Button compact onClick={() => { setShowForm(false); setEditingSchedule(null); }} disabled={busy}>取消</Button>
          <Button compact tone="primary" disabled={busy} onClick={() => void submitSchedule()}>
            {editingSchedule ? '保存策略' : '创建策略'}
          </Button>
        </>}
      >
        <div className="ops-form-grid">
          <label className="ops-field"><span>策略名称</span><input type="text" value={scheduleForm.name} placeholder="工作日高峰" onChange={event => setScheduleForm(value => ({ ...value, name: event.target.value }))} /></label>
          <label className="ops-field"><span>作用范围</span>
            <select value={scheduleForm.scope_type} onChange={event => setScheduleForm(value => ({ ...value, scope_type: event.target.value as 'global' | 'org', org_id: event.target.value === 'org' ? value.org_id : '' }))}>
              <option value="global">全局</option>
              <option value="org">组织专属</option>
            </select>
          </label>
          <label className="ops-field"><span>组织 ID</span><input type="number" min={1} value={scheduleForm.org_id} disabled={scheduleForm.scope_type !== 'org'} onChange={event => setScheduleForm(value => ({ ...value, org_id: event.target.value }))} /></label>
          <label className="ops-field"><span>场景标识</span><input type="text" value={scheduleForm.scene} placeholder="peak / off_peak / weekend" onChange={event => setScheduleForm(value => ({ ...value, scene: event.target.value }))} /></label>
          <label className="ops-field"><span>开始时间</span><input type="time" value={scheduleForm.start_time} onChange={event => setScheduleForm(value => ({ ...value, start_time: event.target.value }))} /></label>
          <label className="ops-field"><span>结束时间</span><input type="time" value={scheduleForm.end_time} onChange={event => setScheduleForm(value => ({ ...value, end_time: event.target.value }))} /></label>
          <label className="ops-field"><span>优先级（小者优先）</span><input type="number" min={1} value={scheduleForm.priority} onChange={event => setScheduleForm(value => ({ ...value, priority: event.target.value }))} /></label>
          <label className="ops-field"><span>时区</span><input type="text" value={scheduleForm.timezone} onChange={event => setScheduleForm(value => ({ ...value, timezone: event.target.value }))} /></label>
        </div>

        <div className="ops-field">
          <span>适用星期</span>
          <div className="ops-checkbox-row">
            {dayLabels.map((label, index) => (
              <label key={label}>
                <input
                  type="checkbox"
                  checked={scheduleForm.days_of_week.includes(index)}
                  onChange={event => setScheduleForm(value => ({
                    ...value,
                    days_of_week: event.target.checked
                      ? [...value.days_of_week, index].sort((left, right) => left - right)
                      : value.days_of_week.filter(day => day !== index)
                  }))}
                />
                {label}
              </label>
            ))}
          </div>
        </div>

        <div className="ops-field">
          <span>生效方式</span>
          <Segmented<DateMode>
            value={scheduleForm.effective_mode}
            onChange={value => setScheduleForm(current => ({ ...current, effective_mode: value }))}
            options={[{ value: 'forever', label: '长期有效' }, { value: 'range', label: '指定时间段' }]}
          />
        </div>
        <div className="ops-form-grid">
          <label className="ops-field"><span>生效日期</span><input type="date" value={scheduleForm.effective_date} onChange={event => setScheduleForm(value => ({ ...value, effective_date: event.target.value }))} /></label>
          {scheduleForm.effective_mode === 'range' && (
            <label className="ops-field"><span>结束日期</span><input type="date" min={scheduleForm.effective_date} value={scheduleForm.expires_date} onChange={event => setScheduleForm(value => ({ ...value, expires_date: event.target.value }))} /></label>
          )}
        </div>
        <div className="ops-callout">
          <Icon name="activity" size={15} />
          <div><strong>折扣率说明</strong><p>折扣率由场景标识匹配当前生效的场景倍率；没有匹配项时使用全局倍率。</p></div>
        </div>
      </Modal>

      <ConfirmDialog
        open={Boolean(pendingToggle)}
        title={pendingToggle?.status === 'active' ? '停用活动策略' : '启用活动策略'}
        description={pendingToggle?.status === 'active' ? '停用后该策略不再参与折扣匹配。' : '启用后该策略将按适用时段参与折扣匹配。'}
        confirmLabel={pendingToggle?.status === 'active' ? '确认停用' : '确认启用'}
        tone={pendingToggle?.status === 'active' ? 'danger' : 'primary'}
        busy={busy}
        onClose={() => setPendingToggle(null)}
        onConfirm={() => { void toggleStatus(); }}
      >
        {pendingToggle && (
          <div className="ops-impact-box">
            <span>操作对象</span>
            <strong>{pendingToggle.name}</strong>
            <p>{formatDays(pendingToggle.days_of_week)} · {timeText(pendingToggle.start_time)}–{timeText(pendingToggle.end_time)}</p>
          </div>
        )}
      </ConfirmDialog>
    </div>
  );
}
