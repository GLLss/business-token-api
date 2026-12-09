import { useMemo, useState } from 'react';
import {
  Button,
  DataPanel,
  Drawer,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  MiniStats,
  PageHeader,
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
  const auditItems = audits.data?.items ?? [];
  const highRiskActions = auditItems.filter(item => ['update_role', 'bulk_suspended', 'reverse', 'rollback'].includes(item.action)).length;
  const activeActors = new Set(auditItems.map(item => item.actor_user_id)).size;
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
    <div className="gw-page ops-page">
      <PageHeader
        title="设计日志"
        description="追踪系统操作、策略设计与关键配置变更，保留完整审计轨迹。"
        actions={<>
          <Button compact onClick={exportAudits}><Icon name="download" size={14} />导出</Button>
          <Button compact onClick={() => { void audits.reload(); notify({ tone: 'neutral', title: '审计记录已刷新' }); }}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <MiniStats items={[
        { icon: 'audit', value: auditItems.length, label: '近期操作' },
        { icon: 'warning', value: highRiskActions, label: '高风险变更' },
        { icon: 'users', value: activeActors, label: '活跃操作人' }
      ]} />

      <DataPanel>
        <div className="gw-toolbar">
          <div className="gw-toolbar-left">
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
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">{filtered.length} 条记录 · 日志保留 180 天</span>
        </div>

        {audits.loading && !audits.data ? <LoadingRows columns={7} /> : audits.error ? <ErrorState message={audits.error} onRetry={audits.reload} /> : filtered.length === 0 ? <EmptyState title="没有匹配的审计记录" description="调整搜索、资源或动作筛选。" /> : (
          <TableShell footer={<><span>显示 {filtered.length} 条记录</span><span>时间使用本地时区展示</span></>}>
            <table className="gw-table ops-table">
              <thead><tr><th>时间</th><th>操作人</th><th>动作</th><th>资源</th><th>目标对象</th><th>结果</th><th className="action-col">详情</th></tr></thead>
              <tbody>{filtered.map(item => (
                <tr key={item.id} tabIndex={0} onClick={() => setDetail(item)} onKeyDown={event => { if (event.key === 'Enter') setDetail(item); }}>
                  <td className="muted tabular">{formatDateTime(item.created_at, true)}</td>
                  <td><div className="gw-cell-main"><span className="gw-avatar">{item.actor_display_name.slice(0, 1)}</span><div><strong>{item.actor_display_name}</strong><div className="gw-cell-sub">UID {item.actor_user_id}</div></div></div></td>
                  <td><span className="gw-status-badge is-muted">{actionLabel(item.action)}</span></td>
                  <td><div className="ops-stacked-cell"><strong>{item.resource_type}</strong><span className="gw-code-tag">{item.resource_id ? `#${item.resource_id}` : '—'}</span></div></td>
                  <td>{item.target_display_name || '—'}</td>
                  <td><StatusTag status="success" label="已记录" /></td>
                  <td><button type="button" className="gw-link-button" onClick={event => { event.stopPropagation(); setDetail(item); }}>查看</button></td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </DataPanel>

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
