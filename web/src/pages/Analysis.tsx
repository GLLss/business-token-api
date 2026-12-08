import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Report { from: string; until: string; dimension: string; items: Array<{ dimension_key: string; requests: number; error_requests: number; total_tokens: number; credits: number; average_latency_ms: number; error_rate: number; rate_limit_hits: number }> }

const labels: Record<string, string> = { model: '模型', api_key: 'Key', seat: '席位' };
export default function Analysis() {
  const { session } = useAuth();
  const token = session?.token ?? '';
  const [dimension, setDimension] = useState('model');
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => {
    request<Report>(`/api/governance/analysis?dimension=${dimension}`, {}, token).then(setReport).catch(cause => setError(cause.message));
  }, [dimension, token]);
  useEffect(() => { load(); }, [load]);
  return (
    <div className="page">
      <div className="page-head"><div><h1>深度分析</h1><p>按模型、Key 与席位下钻用量</p></div>
        <div className="page-head-actions">
          <select className="health-range" value={dimension} onChange={event => setDimension(event.target.value)} aria-label="分析维度">
            {Object.entries(labels).map(([value, title]) => <option key={value} value={value}>{title}分析</option>)}
          </select>
        </div>
      </div>
      {error && <p className="form-error">{error}</p>}
      <Card title={`指标范围：${report ? `${new Date(report.from).toLocaleString()} 至 ${new Date(report.until).toLocaleString()}` : '最近 30 天'}`}>
        <table className="data-table"><thead><tr><th>对象</th><th>请求</th><th>错误率</th><th>Token</th><th>费用</th><th>平均延迟</th><th>限流命中</th></tr></thead><tbody>
          {report?.items.map(item => <tr key={item.dimension_key}><td>{item.dimension_key || '--'}</td><td>{item.requests}</td><td>{(item.error_rate * 100).toFixed(2)}%</td><td>{item.total_tokens}</td><td>{item.credits}</td><td>{Math.round(item.average_latency_ms)} ms</td><td>{item.rate_limit_hits}</td></tr>)}
        </tbody></table>
        {!report?.items.length && <p className="muted">当前范围内暂无请求</p>}
      </Card>
    </div>
  );
}
