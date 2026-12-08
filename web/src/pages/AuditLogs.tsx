import { useEffect, useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import Card from '../components/Card';
import { request } from '../lib/api';

interface Audit { id: number; actor_user_id: number; resource_type: string; resource_id: number; action: string; detail: Record<string, unknown>; created_at: string }
export default function AuditLogs() {
  const { session } = useAuth();
  const [items, setItems] = useState<Audit[]>([]);
  useEffect(() => {
    request<{ items: Audit[] }>('/api/operation-audits?limit=200', {}, session?.token ?? '').then(data => setItems(data.items)).catch(() => setItems([]));
  }, [session?.token]);

  const download = async () => {
    const response = await fetch('/api/operation-audits/export.csv', { headers: session?.token ? { Authorization: `Bearer ${session.token}` } : {} });
    if (!response.ok) return;
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement('a'); link.href = url; link.download = 'audit-logs.csv'; link.click(); URL.revokeObjectURL(url);
  };
  return <div className="page"><div className="page-head"><div><h1>审计日志</h1><p>操作人、对象与变更前后快照</p></div><div className="page-head-actions"><button type="button" className="secondary" onClick={download}>导出 CSV</button></div></div>
    <Card><table className="data-table"><thead><tr><th>时间</th><th>操作人</th><th>对象</th><th>操作</th><th>变更前后</th></tr></thead><tbody>
      {items.map(item => <tr key={item.id}><td>{new Date(item.created_at).toLocaleString()}</td><td>#{item.actor_user_id}</td><td>{item.resource_type} #{item.resource_id}</td><td>{item.action}</td><td><code>{JSON.stringify(item.detail)}</code></td></tr>)}
    </tbody></table>{!items.length && <p className="muted">暂无审计记录</p>}</Card>
  </div>;
}
