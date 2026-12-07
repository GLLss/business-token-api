import { useMemo, useState } from 'react';
import { request } from '../lib/api';
import {
  Button, ConfirmDialog, EmptyState, ErrorState, Icon, LoadingRows, Modal, PageHeader, Panel,
  SearchInput, Select, StatusTag, TableShell, exportCSV, formatDateTime, useOpsRequest, useToast
} from './components';
import type { ItemsResponse } from './types';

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
  | null;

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
  const [search, setSearch] = useState('');
  const [scopeFilter, setScopeFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<PendingAction>(null);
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
  const canManage = role === 'ops_super_admin' || role === 'ops_admin' || role === 'ops_finance_admin';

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

  return (
    <div className="ops-page">
      <PageHeader
        title="倍率管理"
        description="管理全局、模型、组织、套餐、席位、场景和能力倍率，发布后立即作用于后续请求。"
        meta={<span className="ops-count-badge tabular">{pendingApprovals} 待审批 · {activeRatios} 生效中</span>}
        actions={<>
          <Button compact onClick={exportRatios}><Icon name="download" size={14} />导出</Button>
          <Button compact onClick={() => void ratios.reload()}><Icon name="refresh" size={14} />刷新</Button>
          {canManage && <Button compact tone="primary" onClick={() => setShowCreate(true)}><Icon name="plus" size={14} />新建倍率</Button>}
        </>}
      />

      <div className="ops-summary-strip">
        <div><span>待审批版本</span><strong className="tabular">{pendingApprovals}</strong><small>需不同账号完成审批</small></div>
        <div><span>生效中版本</span><strong className="tabular">{activeRatios}</strong><small>网关按倍率连乘计费</small></div>
        <div><span>版本化</span><strong>不可变</strong><small>发布后只能发新版本</small></div>
        <div><span>当前角色</span><strong>{canManage ? '可管理' : '只读'}</strong><small>全部操作写入审计</small></div>
      </div>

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
        {pending && <div className="ops-impact-box">
          <span>操作对象</span>
          <strong>{pending.item.version} · {scopeLabels[pending.item.scope_type]} {pending.item.selector} · {ratioText(pending.item.ratio_micro)}</strong>
          <p>{pending.item.reason || '无变更原因'}</p>
        </div>}
      </ConfirmDialog>
    </div>
  );
}
