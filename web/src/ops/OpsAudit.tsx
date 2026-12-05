import { useMemo, useState } from 'react';
import {
  Button,
  Drawer,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  PageHeader,
  Panel,
  SearchInput,
  Select,
  StatusTag,
  TableShell,
  actionLabel,
  exportCSV,
  formatDateTime,
  useOpsRequest,
  useToast
} from './components';
import type { ItemsResponse, OpsAudit } from './types';

export default function OpsAuditPage({ token }: { token: string }) {
  const notify = useToast();
  const audits = useOpsRequest<ItemsResponse<OpsAudit>>('/api/ops/audits?limit=200', token);
  const [search, setSearch] = useState('');
  const [resource, setResource] = useState('');
  const [action, setAction] = useState('');
  const [detail, setDetail] = useState<OpsAudit | null>(null);
  const resources = useMemo(() => [...new Set((audits.data?.items ?? []).map(item => item.resource_type))], [audits.data]);
  const actions = useMemo(() => [...new Set((audits.data?.items ?? []).map(item => item.action))], [audits.data]);
  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    return (audits.data?.items ?? []).filter(item => {
      const queryMatch = !query || [item.actor_display_name, item.target_display_name, item.resource_type, item.resource_id?.toString(), item.action].some(value => String(value ?? '').toLowerCase().includes(query));
      return queryMatch && (!resource || item.resource_type === resource) && (!action || item.action === action);
    });
  }, [search, resource, action, audits.data]);

  const exportAudits = () => {
    exportCSV('operation-audits.csv', ['时间', '操作人', '目标', '资源', '动作', '资源ID', '详情'], filtered.map(item => [
      item.created_at, item.actor_display_name, item.target_display_name ?? '', item.resource_type,
      actionLabel(item.action), item.resource_id ?? '', JSON.stringify(item.detail)
    ]));
    notify({ tone: 'success', title: '审计记录已导出', message: `${filtered.length} 条记录` });
  };

  return (
    <div className="ops-page">
      <PageHeader
        title="审计日志"
        description="查看高风险操作、角色变更与配置发布证据。"
        meta={<span className="ops-count-badge tabular">{audits.data?.items.length ?? 0} 条近期记录</span>}
        actions={<>
          <Button compact onClick={() => { void audits.reload(); notify({ tone: 'neutral', title: '审计记录已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
          <Button compact tone="primary" onClick={exportAudits}><Icon name="download" size={14} />导出</Button>
        </>}
      />

      <div className="ops-audit-summary">
        <div><span>近期操作</span><strong className="tabular">{audits.data?.items.length ?? 0}</strong><small>最近 200 条</small></div>
        <div><span>高风险动作</span><strong className="tabular">{(audits.data?.items ?? []).filter(item => ['update_role', 'bulk_suspended', 'reverse', 'rollback'].includes(item.action)).length}</strong><small>需重点复核</small></div>
        <div><span>涉及资源</span><strong className="tabular">{resources.length}</strong><small>客户、用户、模型与配置</small></div>
        <div><span>审计状态</span><strong className="ops-healthy-text"><i />持续记录</strong><small>写入后不可修改</small></div>
      </div>

      <Panel className="ops-work-panel">
        <div className="ops-table-toolbar">
          <div className="ops-toolbar-left">
            <SearchInput value={search} onChange={setSearch} placeholder="搜索人员、资源或动作" />
            <Select value={resource} onChange={setResource} label="资源筛选">
              <option value="">全部资源</option>
              {resources.map(item => <option key={item} value={item}>{item}</option>)}
            </Select>
            <Select value={action} onChange={setAction} label="动作筛选">
              <option value="">全部动作</option>
              {actions.map(item => <option key={item} value={item}>{actionLabel(item)}</option>)}
            </Select>
          </div>
          <div className="ops-toolbar-right"><span>{filtered.length} 条记录</span></div>
        </div>

        {audits.loading && !audits.data ? <LoadingRows columns={7} /> : audits.error ? <ErrorState message={audits.error} onRetry={audits.reload} /> : filtered.length === 0 ? <EmptyState title="没有匹配的审计记录" description="调整搜索、资源或动作筛选。" /> : (
          <TableShell footer={<><span>显示 {filtered.length} 条记录</span><span>时间使用本地时区展示</span></>}>
            <table className="ops-table">
              <thead><tr><th>时间</th><th>操作人</th><th>动作</th><th>资源</th><th>目标对象</th><th>结果</th><th className="action-col">详情</th></tr></thead>
              <tbody>{filtered.map(item => (
                <tr key={item.id} tabIndex={0} onClick={() => setDetail(item)} onKeyDown={event => { if (event.key === 'Enter') setDetail(item); }}>
                  <td className="muted tabular">{formatDateTime(item.created_at, true)}</td>
                  <td><div className="ops-person-cell compact"><span className="ops-avatar">{item.actor_display_name.slice(0, 1)}</span><div><strong>{item.actor_display_name}</strong><span>UID {item.actor_user_id}</span></div></div></td>
                  <td><span className="ops-action-label">{actionLabel(item.action)}</span></td>
                  <td><div className="ops-stacked-cell"><strong>{item.resource_type}</strong><span className="ops-code">{item.resource_id ? `#${item.resource_id}` : '—'}</span></div></td>
                  <td>{item.target_display_name || '—'}</td>
                  <td><StatusTag status="success" label="已记录" /></td>
                  <td className="action-col"><button type="button" className="ops-row-action" onClick={event => { event.stopPropagation(); setDetail(item); }}>查看<Icon name="chevronRight" size={12} /></button></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </Panel>

      <Drawer open={Boolean(detail)} title="审计详情" subtitle={detail ? `AUD-${detail.id}` : ''} onClose={() => setDetail(null)}>
        {detail && <div className="ops-detail-stack">
          <div className="ops-detail-hero"><StatusTag status="success" label="操作成功" /><strong>{actionLabel(detail.action)}</strong><span>{formatDateTime(detail.created_at, true)}</span></div>
          <dl className="ops-detail-list">
            <div><dt>操作人</dt><dd>{detail.actor_display_name} · UID {detail.actor_user_id}</dd></div>
            <div><dt>目标对象</dt><dd>{detail.target_display_name || '无'}{detail.target_user_id ? ` · UID ${detail.target_user_id}` : ''}</dd></div>
            <div><dt>资源类型</dt><dd>{detail.resource_type}</dd></div>
            <div><dt>资源 ID</dt><dd className="ops-code">{detail.resource_id ?? '—'}</dd></div>
            <div><dt>动作</dt><dd className="ops-code">{detail.action}</dd></div>
          </dl>
          <div className="ops-json-block"><header><span>变更摘要</span><small>JSON</small></header><pre>{JSON.stringify(detail.detail, null, 2)}</pre></div>
          <div className="ops-callout"><Icon name="lock" size={15} /><div><strong>审计完整性</strong><p>记录包含操作人、目标资源、动作与时间。生产环境应增加独立归档与完整性校验。</p></div></div>
        </div>}
      </Drawer>
    </div>
  );
}
