import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Button,
  ChartLegend,
  Drawer,
  EmptyState,
  ErrorState,
  Icon,
  LoadingRows,
  MetricCard,
  PageHeader,
  Panel,
  SearchInput,
  Segmented,
  Select,
  StatusTag,
  TableShell,
  TrendChart,
  compact,
  exportCSV,
  formatCredits,
  formatDateTime,
  formatNumber,
  percent,
  useOpsRequest,
  useToast
} from './components';
import type { ItemResponse, ItemsResponse, OpsDashboard, OpsRecentRequest } from './types';

type Range = '24h' | '7d' | '30d';

const requestStatus: Record<string, string> = {
  success: '成功',
  error: '失败',
  canceled: '已取消',
  partial_success: '部分成功',
  billing_uncertain: '计费待确认'
};

export default function OpsDashboardPage({ token, canManageModels }: { token: string; canManageModels: boolean }) {
  const notify = useToast();
  const [range, setRange] = useState<Range>('24h');
  const [status, setStatus] = useState('');
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState<OpsRecentRequest | null>(null);
  const dashboard = useOpsRequest<ItemResponse<OpsDashboard>>(`/api/ops/dashboard?range=${range}`, token);
  const recent = useOpsRequest<ItemsResponse<OpsRecentRequest>>('/api/ops/recent-requests?limit=40', token);
  const health = useOpsRequest<{ status: string; dependencies: { name: string; status: string }[] }>('/internal/health', token);
  const model = dashboard.data?.item;

  const filteredRequests = useMemo(() => {
    const query = search.trim().toLowerCase();
    return (recent.data?.items ?? []).filter(item => {
      const statusMatch = !status || item.status === status;
      const queryMatch = !query || [item.request_id, item.trace_id, item.organization, item.model].some(value => value.toLowerCase().includes(query));
      return statusMatch && queryMatch;
    });
  }, [recent.data, search, status]);

  const series = model?.series ?? [];
  const refresh = () => {
    void dashboard.reload();
    void recent.reload();
    notify({ tone: 'neutral', title: '数据已刷新', message: `当前范围 ${range}` });
  };
  const exportRequests = () => {
    exportCSV('operations-recent-requests.csv', ['request_id', '组织', '模型', '状态', 'tokens', '延迟ms', 'credits', '时间'], filteredRequests.map(item => [
      item.request_id, item.organization, item.model, requestStatus[item.status] ?? item.status,
      item.total_tokens, item.latency_ms, item.credits.toFixed(2), item.created_at
    ]));
    notify({ tone: 'success', title: '报表已导出', message: `${filteredRequests.length} 条请求记录` });
  };

  if (dashboard.error) return <div className="ops-page"><PageHeader title="运营概览" description="实时掌握调用、客户与平台风险。" /><ErrorState message={dashboard.error} onRetry={dashboard.reload} /></div>;

  return (
    <div className="ops-page">
      <PageHeader
        title="运营概览"
        description="实时掌握调用、客户与平台风险。"
        meta={<span className="ops-live-badge"><i />LIVE</span>}
        actions={<>
          <Button compact onClick={exportRequests}><Icon name="download" size={14} />导出</Button>
          <Button compact tone="primary" onClick={refresh}><Icon name="refresh" size={14} />刷新</Button>
        </>}
      />

      <div className="ops-metric-grid">
        {!model ? Array.from({ length: 4 }).map((_, index) => <div className="ops-metric ops-metric-skeleton" key={index}><span /><strong /><span /></div>) : <>
          <MetricCard label="请求总量" value={compact(model.summary.requests)} detail="较上一周期" change={model.summary.requests_change} icon="activity" series={series.map(point => point.requests)} />
          <MetricCard label="成功率" value={percent(model.summary.success_rate, 2)} detail="较上一周期" change={model.summary.success_rate_change} icon="check" series={series.map(point => point.requests ? (point.success / point.requests) * 100 : 0)} />
          <MetricCard label="P95 延迟" value={`${formatNumber(model.summary.p95_latency_ms)} ms`} detail="较上一周期" change={model.summary.p95_latency_change} icon="clock" series={series.map(point => point.p95_latency_ms)} />
          <MetricCard label="计费 Credits" value={compact(model.summary.credits_consumed)} detail={`${model.summary.active_organizations} 个活跃组织`} change={model.summary.credits_change} icon="spark" series={series.map(point => point.credits)} />
        </>}
      </div>

      <div className="ops-dashboard-grid">
        <Panel
          className="ops-chart-panel"
          title="调用趋势"
          description="按时间窗口聚合请求量与错误数"
          actions={<Segmented<Range>
            value={range}
            onChange={setRange}
            options={[{ value: '24h', label: '24 小时' }, { value: '7d', label: '7 天' }, { value: '30d', label: '30 天' }]}
          />}
        >
          <div className="ops-chart-head">
            <ChartLegend items={[{ label: '请求量', tone: 'legend-primary' }, { label: '错误数', tone: 'legend-warning' }]} />
            <span className="ops-chart-caption tabular">{formatDateTime(model?.from)} — {formatDateTime(model?.until)}</span>
          </div>
          {dashboard.loading && !model ? <div className="ops-chart-skeleton" /> : <TrendChart data={series} range={range} />}
        </Panel>

        <Panel
          title="模型用量"
          description="调用占比与计费贡献"
          actions={canManageModels ? <Link className="ops-text-link" to="/ops/models">管理模型<Icon name="chevronRight" size={13} /></Link> : undefined}
        >
          <div className="ops-model-mix">
            {!model ? Array.from({ length: 5 }).map((_, index) => <div className="ops-model-mix-row ops-loading-line" key={index}><span /><b /></div>) : model.model_mix.map((item, index) => (
              <div className="ops-model-mix-row" key={item.model}>
                <span className="ops-rank tabular">{String(index + 1).padStart(2, '0')}</span>
                <div className="ops-model-mix-main">
                  <div><strong>{item.model}</strong><span className="tabular">{formatNumber(item.requests)}</span></div>
                  <div className="ops-mix-track"><span style={{ width: `${Math.max(3, item.share * 100)}%` }} /></div>
                </div>
                <div className="ops-model-mix-credits"><strong className="tabular">{compact(item.credits)}</strong><span>credits</span></div>
              </div>
            ))}
          </div>
        </Panel>
      </div>

      <div className="ops-dashboard-secondary">
        <Panel title="需要关注" description="进入对应工作区完成处置" className="ops-task-panel">
          <div className="ops-task-list">
            {model?.tasks.length ? model.tasks.map(task => (
              <Link to={task.href} className="ops-task-row" key={task.id}>
                <span className={`ops-task-icon ops-task-icon-${task.severity}`}><Icon name={task.severity === 'danger' ? 'warning' : 'clock'} size={15} /></span>
                <div><strong>{task.title}</strong><span>{task.count} 项待处理</span></div>
                <Icon name="chevronRight" size={14} />
              </Link>
            )) : <EmptyState title="今日无待处理事项" description="审批、对账和风险队列均为空。" />}
          </div>
        </Panel>

        <Panel title="系统状态" description="过去 24 小时运行摘要">
          <div className="ops-system-grid">
            <div><span>API 网关</span><strong><i className={health.data?.status === 'pass' ? 'ops-dot-success' : 'ops-dot-warning'} />{health.data?.status === 'pass' ? '运行正常' : health.loading ? '检查中' : '异常'}</strong></div>
            <div><span>PostgreSQL</span><strong><i className={dependencyPass(health.data, 'postgres') ? 'ops-dot-success' : 'ops-dot-warning'} />{dependencyPass(health.data, 'postgres') ? '连接正常' : '检查中'}</strong></div>
            <div><span>Redis</span><strong><i className={dependencyPass(health.data, 'redis') ? 'ops-dot-success' : 'ops-dot-warning'} />{dependencyPass(health.data, 'redis') ? '连接正常' : '检查中'}</strong></div>
            <div><span>MQ</span><strong><i className={dependencyPass(health.data, 'mq') ? 'ops-dot-success' : 'ops-dot-warning'} />{dependencyPass(health.data, 'mq') ? '连接正常' : '检查中'}</strong></div>
            <div><span>当前版本</span><strong className="tabular">2026.12.04</strong></div>
            <div><span>生成时间</span><strong className="tabular">{formatDateTime(model?.generated_at)}</strong></div>
          </div>
        </Panel>
      </div>

      <Panel
        className="ops-recent-panel"
        title="最近请求"
        description="跨组织实时请求明细"
        actions={<div className="ops-inline-filters">
          <SearchInput value={search} onChange={setSearch} placeholder="request_id / 组织 / 模型" />
          <Select value={status} onChange={setStatus} label="状态筛选">
            <option value="">全部状态</option>
            <option value="success">成功</option>
            <option value="error">失败</option>
            <option value="partial_success">部分成功</option>
            <option value="canceled">已取消</option>
          </Select>
        </div>}
      >
        {recent.loading && !recent.data ? <LoadingRows columns={8} /> : recent.error ? <ErrorState message={recent.error} onRetry={recent.reload} /> : filteredRequests.length === 0 ? <EmptyState title="没有匹配的请求" description="修改搜索词或状态筛选。" /> : (
          <TableShell footer={<><span>显示 {filteredRequests.length} 条请求</span><span>实时更新 · 最近 40 条</span></>}>
            <table className="ops-table">
              <thead><tr><th>Request ID</th><th>组织</th><th>模型</th><th>状态</th><th className="numeric">Tokens</th><th className="numeric">延迟</th><th className="numeric">Credits</th><th>时间</th></tr></thead>
              <tbody>{filteredRequests.map(item => (
                <tr key={item.id} onClick={() => setSelected(item)} tabIndex={0} onKeyDown={event => { if (event.key === 'Enter') setSelected(item); }}>
                  <td><span className="ops-code">{item.request_id}</span></td>
                  <td>{item.organization}</td>
                  <td><span className="ops-model-name"><i />{item.model}</span></td>
                  <td><StatusTag status={item.status} label={requestStatus[item.status] ?? item.status} /></td>
                  <td className="numeric tabular">{formatNumber(item.total_tokens)}</td>
                  <td className="numeric tabular">{formatNumber(item.latency_ms)} ms</td>
                  <td className="numeric tabular">{formatCredits(item.credits)}</td>
                  <td className="muted tabular">{formatDateTime(item.created_at, true)}</td>
                </tr>
              ))}</tbody>
            </table>
          </TableShell>
        )}
      </Panel>

      <Drawer open={Boolean(selected)} title="请求详情" subtitle={selected?.request_id} onClose={() => setSelected(null)}>
        {selected && <div className="ops-detail-stack">
          <div className="ops-detail-hero"><StatusTag status={selected.status} label={requestStatus[selected.status] ?? selected.status} /><strong className="tabular">{formatNumber(selected.total_tokens)} tokens</strong><span>{formatCredits(selected.credits)} credits</span></div>
          <dl className="ops-detail-list">
            <div><dt>组织</dt><dd>{selected.organization}</dd></div>
            <div><dt>模型</dt><dd>{selected.model}</dd></div>
            <div><dt>响应延迟</dt><dd className="tabular">{formatNumber(selected.latency_ms)} ms</dd></div>
            <div><dt>请求时间</dt><dd className="tabular">{formatDateTime(selected.created_at, true)}</dd></div>
            <div><dt>Request ID</dt><dd className="ops-code">{selected.request_id}</dd></div>
            <div><dt>Trace ID</dt><dd className="ops-code">{selected.trace_id}</dd></div>
          </dl>
          <div className="ops-callout"><Icon name="activity" size={15} /><div><strong>链路追踪</strong><p>请求、模型路由与计费事件已使用同一 trace_id 关联。</p></div></div>
        </div>}
      </Drawer>
    </div>
  );
}

function dependencyPass(report: { dependencies: { name: string; status: string }[] } | null, name: string) {
  return report?.dependencies.some(item => item.name === name && item.status === 'pass') ?? false;
}
