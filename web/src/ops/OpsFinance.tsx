import { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { request } from '../lib/api';
import {
  Button,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  PageHeader,
  Panel,
  SearchInput,
  StatusTag,
  TableShell,
  exportCSV,
  formatDateTime,
  formatNumber,
  useOpsRequest,
  useToast
} from './components';
import type { ItemsResponse, PriceVersion } from './types';

interface ReconciliationRun {
  id: number;
  period_start: string;
  period_end: string;
  status: string;
  total_records: number;
  difference_count: number;
  run_at: string;
}

interface ReconciliationDifference {
  id: number;
  run_id: number;
  user_id: number;
  request_id?: string;
  difference_type: string;
  amount: number;
  status: string;
  created_at: string;
}

type Tab = 'pricing' | 'reconciliation';
type PendingAction =
  | { kind: 'approve-price' | 'publish-price'; item: PriceVersion }
  | { kind: 'approve-difference' | 'resolve-difference' | 'reverse-difference'; item: ReconciliationDifference }
  | null;

const differenceLabels: Record<string, string> = {
  missing_usage: '缺失用量',
  duplicate_usage: '重复用量',
  missing_billing: '缺失账务',
  duplicate_billing: '重复账务',
  frozen_leak: '冻结泄漏',
  amount_mismatch: '金额不一致'
};

export default function OpsFinancePage({ token, role }: { token: string; role: string }) {
  const notify = useToast();
  const [params, setParams] = useSearchParams();
  const tab: Tab = params.get('tab') === 'reconciliation' ? 'reconciliation' : 'pricing';
  const [priceSearch, setPriceSearch] = useState('');
  const [selectedRun, setSelectedRun] = useState<number | null>(null);
  const [pending, setPending] = useState<PendingAction>(null);
  const [busy, setBusy] = useState(false);
  const prices = useOpsRequest<ItemsResponse<PriceVersion>>('/api/ops/price-versions', token);
  const runs = useOpsRequest<ItemsResponse<ReconciliationRun>>('/api/ops/reconciliation/runs', token);
  const differences = useOpsRequest<ItemsResponse<ReconciliationDifference>>(selectedRun ? `/api/ops/reconciliation/runs/${selectedRun}/differences` : null, token);
  const canManageFinance = role === 'ops_super_admin' || role === 'ops_finance_admin';

  useEffect(() => {
    if (!selectedRun && runs.data?.items.length) setSelectedRun(runs.data.items[0].id);
  }, [runs.data, selectedRun]);

  const filteredPrices = useMemo(() => {
    const query = priceSearch.toLowerCase().trim();
    return (prices.data?.items ?? []).filter(item => !query || [item.model, item.reason, item.status].some(value => value.toLowerCase().includes(query)));
  }, [prices.data, priceSearch]);
  const pendingPrices = (prices.data?.items ?? []).filter(item => item.status === 'draft').length;
  const openDifferences = (differences.data?.items ?? []).filter(item => item.status === 'open').length;
  const currentRun = runs.data?.items.find(item => item.id === selectedRun);

  const changeTab = (next: Tab) => {
    const nextParams = new URLSearchParams(params);
    nextParams.set('tab', next);
    setParams(nextParams);
  };
  const performPriceAction = async () => {
    if (!pending || !('input_credits_per_1k' in pending.item)) return;
    setBusy(true);
    const endpoint = pending.kind === 'approve-price' ? 'approve' : 'publish';
    try {
      await request(`/api/ops/price-versions/${pending.item.id}/${endpoint}`, { method: 'POST', body: JSON.stringify({}) }, token);
      notify({ tone: 'success', title: endpoint === 'approve' ? '价格版本已审批' : '价格版本已发布', message: `${pending.item.model} · PV-${pending.item.id}` });
      setPending(null);
      await prices.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '价格操作失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };
  const runReconciliation = async () => {
    const until = new Date();
    const from = new Date(until.getTime() - 24 * 60 * 60 * 1000);
    try {
      await request(`/api/ops/reconciliation/runs?from=${encodeURIComponent(from.toISOString())}&until=${encodeURIComponent(until.toISOString())}`, { method: 'POST' }, token);
      notify({ tone: 'success', title: '对账任务已完成', message: '已生成新的对账批次和差异记录' });
      await runs.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '对账执行失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    }
  };
  const performDifferenceAction = async () => {
    if (!pending || !('difference_type' in pending.item)) return;
    setBusy(true);
    let endpoint = '';
    let body: Record<string, string> | undefined;
    if (pending.kind === 'approve-difference') {
      endpoint = 'approve';
      body = { reason: '运营财务复核通过' };
    } else if (pending.kind === 'resolve-difference') {
      endpoint = 'resolve';
      body = { status: 'manual_confirmed' };
    } else {
      endpoint = 'reverse';
    }
    try {
      await request(`/api/ops/reconciliation/differences/${pending.item.id}/${endpoint}`, {
        method: 'POST',
        ...(body ? { body: JSON.stringify(body) } : {})
      }, token);
      notify({ tone: 'success', title: '差异状态已更新', message: `${differenceLabels[pending.item.difference_type] ?? pending.item.difference_type} · #${pending.item.id}` });
      setPending(null);
      await differences.reload();
      await runs.reload();
    } catch (cause) {
      notify({ tone: 'danger', title: '差异处理失败', message: cause instanceof Error ? cause.message : '请稍后重试' });
    } finally {
      setBusy(false);
    }
  };
  const exportFinance = () => {
    if (tab === 'pricing') {
      exportCSV('operation-price-versions.csv', ['版本', '模型', '输入价格', '输出价格', '状态', '原因', '创建时间'], filteredPrices.map(item => [
        `PV-${item.id}`, item.model, item.input_credits_per_1k, item.output_credits_per_1k, item.status, item.reason, item.created_at
      ]));
    } else {
      exportCSV('operation-reconciliation-differences.csv', ['差异ID', '类型', '金额', '状态', '请求ID', '创建时间'], (differences.data?.items ?? []).map(item => [
        item.id, differenceLabels[item.difference_type] ?? item.difference_type, item.amount, item.status, item.request_id ?? '', item.created_at
      ]));
    }
    notify({ tone: 'success', title: '财务数据已导出' });
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="财务与对账"
        description="处理价格审批、账务差异和资金风险。"
        meta={<span className="ops-count-badge tabular">{pendingPrices} 待审批 · {openDifferences} 待处理</span>}
        actions={<>
          <Button compact onClick={exportFinance}><Icon name="download" size={14} />导出</Button>
          <Button compact tone="primary" onClick={() => { void prices.reload(); void runs.reload(); notify({ tone: 'neutral', title: '财务数据已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <div className="ops-summary-strip">
        <div><span>待审批价格</span><strong className="tabular">{pendingPrices}</strong><small>需不同账号完成审批</small></div>
        <div><span>已发布版本</span><strong className="tabular">{(prices.data?.items ?? []).filter(item => item.status === 'published').length}</strong><small>保留完整价格历史</small></div>
        <div><span>未关闭差异</span><strong className="tabular">{openDifferences}</strong><small>冲正前必须审批</small></div>
        <div><span>当前角色</span><strong>{canManageFinance ? '可处置' : '只读'}</strong><small>{role === 'ops_finance_admin' ? '财务运营' : role === 'ops_super_admin' ? '超级管理员' : '管理员'}</small></div>
      </div>

      <div className="ops-tabs" role="tablist">
        <button type="button" role="tab" aria-selected={tab === 'pricing'} className={tab === 'pricing' ? 'active' : ''} onClick={() => changeTab('pricing')}>价格审批 <span>{pendingPrices}</span></button>
        <button type="button" role="tab" aria-selected={tab === 'reconciliation'} className={tab === 'reconciliation' ? 'active' : ''} onClick={() => changeTab('reconciliation')}>对账差异 <span>{openDifferences}</span></button>
      </div>

      {tab === 'pricing' && (
        <Panel actions={<SearchInput value={priceSearch} onChange={setPriceSearch} placeholder="搜索模型或变更原因" />}>
          {prices.loading && !prices.data ? <LoadingRows columns={7} /> : prices.error ? <ErrorState message={prices.error} onRetry={prices.reload} /> : filteredPrices.length === 0 ? <EmptyState title="暂无价格版本" description="创建新的价格版本后会显示在这里。" /> : (
            <TableShell footer={<><span>{filteredPrices.length} 个价格版本</span><span>提交、审批与发布操作全部写入审计</span></>}>
              <table className="ops-table">
                <thead><tr><th>版本</th><th>模型</th><th className="numeric">输入 / 1K</th><th className="numeric">输出 / 1K</th><th>状态</th><th>变更原因</th><th>创建时间</th><th className="action-col">操作</th></tr></thead>
                <tbody>{filteredPrices.map(item => (
                  <tr key={item.id}>
                    <td className="ops-code">PV-{item.id}</td>
                    <td><strong>{item.model}</strong></td>
                    <td className="numeric tabular">{formatNumber(item.input_credits_per_1k)}</td>
                    <td className="numeric tabular">{formatNumber(item.output_credits_per_1k)}</td>
                    <td><StatusTag status={item.status} label={item.status === 'draft' ? '待审批' : item.status === 'published' ? '已发布' : item.status === 'approved' ? '已审批' : item.status} /></td>
                    <td className="muted">{item.reason || '—'}</td>
                    <td className="muted tabular">{formatDateTime(item.created_at)}</td>
                    <td className="action-col"><div className="ops-row-actions">
                      {canManageFinance && item.status === 'draft' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'approve-price', item })}>审批</button>}
                      {canManageFinance && item.status === 'approved' && <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'publish-price', item })}>发布</button>}
                      {(!canManageFinance || !['draft', 'approved'].includes(item.status)) && <span className="muted">—</span>}
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </TableShell>
          )}
        </Panel>
      )}

      {tab === 'reconciliation' && (
        <div className="ops-finance-grid">
          <Panel
            title="对账批次"
            description="可重跑、幂等并保留差异快照"
            actions={canManageFinance ? <Button compact tone="primary" onClick={runReconciliation}><Icon name="activity" size={13} />发起对账</Button> : undefined}
          >
            {runs.loading && !runs.data ? <LoadingRows columns={2} rows={5} /> : runs.error ? <ErrorState message={runs.error} onRetry={runs.reload} /> : !runs.data?.items.length ? <EmptyState title="暂无对账任务" description="发起一次对账后查看差异。" /> : (
              <div className="ops-run-list">
                {runs.data.items.map(item => (
                  <button type="button" key={item.id} className={selectedRun === item.id ? 'active' : ''} onClick={() => setSelectedRun(item.id)}>
                    <span className="ops-run-icon"><Icon name="activity" size={15} /></span>
                    <div><strong>RUN-{item.id}</strong><span>{formatDateTime(item.period_start)} — {formatDateTime(item.period_end)}</span></div>
                    <div><StatusTag status={item.difference_count ? 'warning' : 'success'} label={`${item.difference_count} 个差异`} /><small>{formatNumber(item.total_records)} 条记录</small></div>
                  </button>
                ))}
              </div>
            )}
          </Panel>

          <Panel
            title={selectedRun ? `差异明细 · RUN-${selectedRun}` : '差异明细'}
            description={currentRun ? `${formatDateTime(currentRun.run_at)} 执行 · ${currentRun.difference_count} 个差异` : '选择左侧对账批次'}
          >
            {!selectedRun ? <EmptyState title="请选择对账批次" description="从左侧选择一个批次查看差异。" /> : differences.loading && !differences.data ? <LoadingRows columns={6} /> : differences.error ? <ErrorState message={differences.error} onRetry={differences.reload} /> : !differences.data?.items.length ? <EmptyState title="本批次无差异" description="所有账务记录均已核对一致。" /> : (
              <TableShell footer={<><span>{differences.data.items.length} 条差异</span><span>冲正必须审批并生成反向流水</span></>}>
                <table className="ops-table ops-compact-table">
                  <thead><tr><th>类型</th><th>请求</th><th className="numeric">金额</th><th>状态</th><th>创建时间</th><th className="action-col">处置</th></tr></thead>
                  <tbody>{differences.data.items.map(item => (
                    <tr key={item.id}>
                      <td><strong>{differenceLabels[item.difference_type] ?? item.difference_type}</strong><span className="ops-subline">#{item.id}</span></td>
                      <td className="ops-code">{item.request_id ?? '—'}</td>
                      <td className="numeric tabular">{formatNumber(item.amount)}</td>
                      <td><StatusTag status={item.status} label={item.status === 'open' ? '待处理' : item.status === 'reversed' ? '已冲正' : item.status === 'manual_confirmed' ? '人工确认' : item.status} /></td>
                      <td className="muted tabular">{formatDateTime(item.created_at)}</td>
                      <td className="action-col"><div className="ops-row-actions">
                        {canManageFinance && item.status === 'open' && <>
                          <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'approve-difference', item })}>审批</button>
                          <button type="button" className="ops-row-action" onClick={() => setPending({ kind: 'resolve-difference', item })}>确认</button>
                          <button type="button" className="ops-row-action danger" onClick={() => setPending({ kind: 'reverse-difference', item })}>冲正</button>
                        </>}
                        {!canManageFinance && <span className="muted">只读</span>}
                      </div></td>
                    </tr>
                  ))}</tbody>
                </table>
              </TableShell>
            )}
          </Panel>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(pending)}
        title={pending?.kind === 'publish-price' ? '发布价格版本' : pending?.kind === 'reverse-difference' ? '确认冲正' : pending?.kind === 'approve-difference' ? '批准差异处置' : pending?.kind === 'resolve-difference' ? '确认人工处理' : '审批价格版本'}
        description={pending?.kind === 'reverse-difference' ? '冲正不会修改原始流水，而是生成反向补偿记录。此操作不可撤回。' : '确认完成当前操作？变更将立即写入版本状态和审计日志。'}
        confirmLabel={pending?.kind === 'reverse-difference' ? '确认冲正' : pending?.kind === 'publish-price' ? '确认发布' : '确认'}
        tone={pending?.kind === 'reverse-difference' ? 'danger' : 'primary'}
        busy={busy}
        onClose={() => setPending(null)}
        onConfirm={() => {
          if (pending?.kind.includes('price')) void performPriceAction();
          else void performDifferenceAction();
        }}
      >
        {pending && <div className="ops-impact-box">
          <span>操作对象</span>
          <strong>{'difference_type' in pending.item ? `${differenceLabels[pending.item.difference_type] ?? pending.item.difference_type} · #${pending.item.id}` : `${pending.item.model} · PV-${pending.item.id}`}</strong>
          <p>{'difference_type' in pending.item ? `影响金额 ${formatNumber(pending.item.amount)} credits` : '审批后仍需完成发布步骤才会对线上价格生效。'}</p>
        </div>}
      </ConfirmDialog>
    </div>
  );
}
