import { useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Price { model: string; input_credits_per_1k: number; output_credits_per_1k: number; status: string }
export default function ModelPrices() {
  const { session } = useAuth();
  const [items, setItems] = useState<Price[]>([]);
  useEffect(() => {
    request<{ items: Price[] }>('/api/governance/model-prices', {}, session?.token ?? '').then(data => setItems(data.items)).catch(() => setItems([]));
  }, [session?.token]);
  return <div className="page"><div className="page-head"><div><h1>模型与价格</h1><p>统一模型能力和计价口径</p></div></div>
    <Card><table className="data-table"><thead><tr><th>模型</th><th>输入价格 / 1K</th><th>输出价格 / 1K</th><th>状态</th></tr></thead><tbody>
      {items.map(item => <tr key={item.model}><td>{item.model}</td><td>{item.input_credits_per_1k}</td><td>{item.output_credits_per_1k}</td><td>{item.status}</td></tr>)}
    </tbody></table>{!items.length && <p className="muted">暂无模型价格</p>}</Card>
  </div>;
}
