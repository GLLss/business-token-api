import { useMemo, useState } from 'react';
import { Icon, useOpsRequest, useToast } from '../../ops/components';
import type { AnalysisItem, UserApiKey, UsageReport } from '../types';
import ApiKeyCreateModal from '../components/ApiKeyCreateModal';

const formatDate = (value: string | null) => {
  if (!value) return '未使用';
  const date = new Date(value);
  return `${date.getMonth() + 1}-${String(date.getDate()).padStart(2, '0')}`;
};

export default function ApiUsagePage({ token }: { token: string }) {
  const notify = useToast();
  const report = useOpsRequest<UsageReport>('/api/usage/report?scope=my&range=7d', token);
  const analysis = useOpsRequest<{ items: AnalysisItem[] }>('/api/governance/analysis?dimension=model', token);
  const keys = useOpsRequest<{ items: UserApiKey[] }>('/api/api-keys', token);

  const [copied, setCopied] = useState(false);
  const [showCreate, setShowCreate] = useState(false);
  const summary = report.data?.summary;
  const trend = report.data?.trend ?? [];

  const modelItems = useMemo(() => {
    const items = [...(analysis.data?.items ?? [])].sort((left, right) => right.total_tokens - left.total_tokens);
    const total = items.reduce((sum, item) => sum + item.total_tokens, 0) || 1;
    return items.slice(0, 5).map(item => ({
      name: item.dimension_key,
      percent: Math.round((item.total_tokens / total) * 100),
      latency: item.average_latency_ms,
      requests: item.requests
    }));
  }, [analysis.data]);

  const totalRequests = (analysis.data?.items ?? []).reduce((sum, item) => sum + item.requests, 0);
  const totalErrors = (analysis.data?.items ?? []).reduce((sum, item) => sum + item.error_requests, 0);
  const successRate = totalRequests > 0 ? ((totalRequests - totalErrors) / totalRequests * 100).toFixed(1) : '—';
  const averageLatency = useMemo(() => {
    const items = analysis.data?.items ?? [];
    const weighted = items.reduce((sum, item) => sum + item.average_latency_ms * item.requests, 0);
    return totalRequests > 0 ? Math.round(weighted / totalRequests) : 0;
  }, [analysis.data, totalRequests]);

  const copyConfig = async () => {
    try {
      await navigator.clipboard.writeText('baseURL: https://你的网关域名/v1  // Authorization: Bearer <API Key>');
      setCopied(true);
      notify({ tone: 'success', title: '接入配置已复制', message: '将 Base URL 与鉴权头粘贴到你的 SDK 配置中。' });
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      notify({ tone: 'neutral', title: '复制失败', message: '请手动复制接入说明。' });
    }
  };

  const trendPath = useMemo(() => {
    if (trend.length === 0) return '';
    const values = trend.map(point => point.requests);
    const max = Math.max(...values, 1);
    const width = 594;
    const step = width / Math.max(values.length - 1, 1);
    return values.map((value, index) => {
      const x = 38 + index * step;
      const y = 174 - (value / max) * 150;
      return `${index === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`;
    }).join(' ');
  }, [trend]);

  return (
    <div className="gw-page console-page api-key-page">
      <div className="gw-data-panel" style={{ marginBottom: 12 }}>
        <div className="gw-toolbar">
          <button className="gw-button" type="button" onClick={copyConfig}><Icon name={copied ? 'check' : 'command'} size={14} /> {copied ? '已复制' : '复制接入配置'}</button>
          <button className="gw-button gw-button-accent" type="button" onClick={() => setShowCreate(true)}><Icon name="plus" size={14} /> 新建 API Key</button>
          <div className="gw-toolbar-spacer" />
          <span className="gw-toolbar-meta">共 {keys.data?.items.length ?? 0} 个 API Key</span>
        </div>
      </div>

      <div className="gw-mini-stats">
        <div className="gw-mini-stat"><div className="gw-mini-icon"><Icon name="activity" size={15} /></div><div><div className="gw-mini-value">{(summary?.requests ?? 0).toLocaleString()}</div><div className="gw-mini-label">近 7 天调用</div></div></div>
        <div className="gw-mini-stat"><div className="gw-mini-icon"><Icon name="binary" size={15} /></div><div><div className="gw-mini-value">{(summary?.used_credits ?? 0).toLocaleString()}</div><div className="gw-mini-label">Tokens 消耗</div></div></div>
        <div className="gw-mini-stat"><div className="gw-mini-icon"><Icon name="link" size={15} /></div><div><div className="gw-mini-value">{keys.data?.items.length ?? 0}</div><div className="gw-mini-label">API Keys</div></div></div>
        <div className="gw-mini-stat"><div className="gw-mini-icon"><Icon name="check" size={15} /></div><div><div className="gw-mini-value">{successRate}{successRate === '—' ? '' : '%'}</div><div className="gw-mini-label">请求成功率</div></div></div>
      </div>

      <div className="gw-user-grid">
        <section className="gw-panel">
          <div className="gw-panel-head">
            <div><div className="gw-panel-title">最近 7 天调用趋势</div><div className="gw-panel-subtitle">请求量走势</div></div>
            <span className="gw-status-badge">正常</span>
          </div>
          {trendPath
            ? <svg className="gw-chart" viewBox="0 0 650 220" role="img" aria-label="最近 7 天调用趋势">
                <title>最近 7 天调用趋势</title>
                {[24, 74, 124, 174].map(y => <line key={y} className="gw-grid-line" x1="38" y1={y} x2="632" y2={y} />)}
                <path className="gw-main-area" d={`${trendPath} L632 174 L38 174 Z`} />
                <path className="gw-main-line" d={trendPath} />
                <text x="38" y="196">{trend[0]?.timestamp.slice(5, 10)}</text>
                <text x="588" y="196">{trend[trend.length - 1]?.timestamp.slice(5, 10)}</text>
              </svg>
            : <div style={{ padding: 32 }} className="plan-muted">暂无趋势数据</div>}
        </section>
        <section className="gw-panel">
          <div className="gw-panel-head"><div><div className="gw-panel-title">模型分布</div><div className="gw-panel-subtitle">按 Token 消耗排序</div></div></div>
          <div className="gw-model-list">
            {modelItems.map(item => (
              <div className="gw-model-row" key={item.name}>
                <div className="gw-model-row-top"><span className="gw-model-name">{item.name}</span><span className="gw-model-value">{item.percent}%</span></div>
                <div className="gw-track" role="progressbar" aria-label={`${item.name} Token 占比`} aria-valuenow={item.percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${item.percent}%` }} /></div>
              </div>
            ))}
            {modelItems.length === 0 && <div style={{ padding: 12 }} className="plan-muted">暂无模型调用</div>}
          </div>
          <div className="gw-model-foot"><span>近 7 天请求 <strong>{totalRequests.toLocaleString()}</strong></span><span>平均时延 <strong>{averageLatency}ms</strong></span></div>
        </section>
      </div>

      <div className="gw-data-panel">
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>API Key</th><th>类型</th><th>限流</th><th>最近调用</th><th>状态</th></tr></thead>
            <tbody>
              {(keys.data?.items ?? []).map(key => (
                <tr key={key.id}>
                  <td><strong>{key.name}</strong><div className="gw-cell-sub">{key.key_prefix}…</div></td>
                  <td>{key.key_type === 'standard' ? '标准' : key.key_type === 'coding_plan' ? 'Coding Plan' : key.key_type === 'token_plan' ? 'Token Plan' : key.key_type}</td>
                  <td>{key.rate_limit_per_minute} RPM · {key.rate_limit_tpm.toLocaleString()} TPM</td>
                  <td>{formatDate(key.last_used_at)}</td>
                  <td><span className={`gw-status-badge${key.status === 'active' ? '' : ' is-warning'}`}>{key.status === 'active' ? '正常' : key.status === 'suspended' ? '已停用' : key.status}</span></td>
                </tr>
              ))}
              {(keys.data?.items ?? []).length === 0 && <tr><td colSpan={5}><div style={{ padding: 18 }} className="plan-muted">暂无 API Key，点击右上角「新建 API Key」创建。</div></td></tr>}
            </tbody>
          </table>
        </div>
        <div className="gw-table-foot"><span>显示 1-{keys.data?.items.length ?? 0} 条</span><span className="gw-page-size-note">每页 10 条</span></div>
      </div>

      <ApiKeyCreateModal
        open={showCreate}
        token={token}
        onClose={() => setShowCreate(false)}
        onCreated={() => keys.reload()}
      />
    </div>
  );
}
