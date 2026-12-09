import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { request } from '../lib/api';
import {
  Button, ConfirmDialog, EmptyState, ErrorState, Icon, LoadingRows, PageHeader, Panel,
  MiniStats, StatusTag, TableShell, exportCSV, formatDateTime, formatNumber, useOpsRequest, useToast
} from './components';
import type { ItemsResponse } from './types';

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

type PendingAction =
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
  const [selectedRun, setSelectedRun] = useState<number | null>(null);
  const [pending, setPending] = useState<PendingAction>(null);
  const [busy, setBusy] = useState(false);
  const runs = useOpsRequest<ItemsResponse<ReconciliationRun>>('/api/ops/reconciliation/runs', token);
  const differences = useOpsRequest<ItemsResponse<ReconciliationDifference>>(selectedRun ? `/api/ops/reconciliation/runs/${selectedRun}/differences` : null, token);
  const canManageFinance = role === 'ops_super_admin' || role === 'ops_finance_admin';

  useEffect(() => {
    if (!selectedRun && runs.data?.items.length) setSelectedRun(runs.data.items[0].id);
  }, [runs.data, selectedRun]);

  const openDifferences = (differences.data?.items ?? []).filter(item => item.status === 'open').length;
  const currentRun = runs.data?.items.find(item => item.id === selectedRun);
  const runCount = runs.data?.items.length ?? 0;
  const checkedRecords = runs.data?.items.reduce((total, item) => total + item.total_records, 0) ?? 0;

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
    exportCSV('operation-reconciliation-differences.csv', ['差异ID', '类型', '金额', '状态', '请求ID', '创建时间'], (differences.data?.items ?? []).map(item => [
      item.id, differenceLabels[item.difference_type] ?? item.difference_type, item.amount, item.status, item.request_id ?? '', item.created_at
    ]));
    notify({ tone: 'success', title: '财务数据已导出' });
  };

  return (
    <div className="gw-page ops-page">
      <PageHeader
        title="财务与对账"
        description="账务差异识别与资金风险处置；模型定价在「模型管理」维护。"
        actions={<>
          <Button compact onClick={exportFinance}><Icon name="download" size={14} />导出</Button>
          <Button compact onClick={() => { void runs.reload(); void differences.reload(); notify({ tone: 'neutral', title: '财务数据已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <MiniStats items={[
        { icon: 'warning', value: openDifferences, label: '未关闭账务差异' },
        { icon: 'activity', value: runCount, label: '历史对账批次' },
        { icon: 'binary', value: formatNumber(checkedRecords), label: '累计核对记录' },
        { icon: 'lock', value: canManageFinance ? '可处置' : '只读', label: role === 'ops_finance_admin' ? '财务运营权限' : role === 'ops_super_admin' ? '超级管理员权限' : '管理员权限' }
      ]} />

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

      <ConfirmDialog
        open={Boolean(pending)}
        title="处置账务差异"
        description="确认执行当前操作？操作将写入审计日志。"
        confirmLabel="确认处置"
        tone="primary"
        busy={busy}
        onClose={() => setPending(null)}
        onConfirm={() => { void performDifferenceAction(); }}
      >
        {pending && <div className="ops-impact-box">
          <span>操作对象</span>
          <strong>{differenceLabels[pending.item.difference_type] ?? pending.item.difference_type} · #{pending.item.id}</strong>
        </div>}
      </ConfirmDialog>
    </div>
  );
}
