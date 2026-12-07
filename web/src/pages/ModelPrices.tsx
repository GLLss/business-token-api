import { useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Price {
  model: string;
  input_price_micro_yuan_per_million: number;
  output_price_micro_yuan_per_million: number;
  cache_read_price_micro_yuan_per_million: number;
  input_cny_per_million: number;
  output_cny_per_million: number;
  cache_read_cny_per_million: number;
  input_credit_coeff: number;
  cached_input_credit_coeff: number;
  output_credit_coeff: number;
  status: string;
}

export default function ModelPrices() {
  const { session } = useAuth();
  const [items, setItems] = useState<Price[]>([]);
  useEffect(() => {
    request<{ items: Price[] }>('/api/governance/model-prices', {}, session?.token ?? '').then(data => setItems(data.items)).catch(() => setItems([]));
  }, [session?.token]);
  return <div className="page"><div className="page-head"><div><h1>模型与价格</h1><p>API 模式按 元/百万Token 计价，输入与输出分别结算</p></div></div>
    <Card><table className="data-table"><thead><tr>
        <th>模型</th>
        <th>输入价格<br /><small>元/百万 tokens</small></th>
        <th>输出价格<br /><small>元/百万 tokens</small></th>
        <th>缓存读取<br /><small>元/百万 tokens</small></th>
        <th>抵扣系数（输入 / 缓存 / 输出）<br /><small>Credits / 万 tokens</small></th>
      </tr></thead><tbody>
      {items.map(item => <tr key={item.model}>
        <td>{item.model}</td>
        <td>{item.input_cny_per_million.toFixed(2)}</td>
        <td>{item.output_cny_per_million.toFixed(2)}</td>
        <td>{item.cache_read_cny_per_million.toFixed(2)}</td>
        <td>{item.input_credit_coeff} / {item.cached_input_credit_coeff} / {item.output_credit_coeff}</td>
      </tr>)}
    </tbody></table>
    <p className="muted">模型消耗 Credits =（输入 Token × Input 系数 + 缓存命中 Token × Cached Input 系数 + 输出 Token × Output 系数）/ 10000</p>
    {!items.length && <p className="muted">暂无模型价格</p>}</Card>
  </div>;
}
