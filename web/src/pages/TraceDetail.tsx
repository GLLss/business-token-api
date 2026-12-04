import { useParams } from 'react-router-dom';
import Card from '../components/Card';

export default function TraceDetail() {
  const { traceId } = useParams();
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>Trace 详情</h1>
          <p>调用链追踪入口</p>
        </div>
      </div>
      <Card title="Trace Context">
        <dl>
          <dt>trace_id</dt><dd>{traceId}</dd>
          <dt>状态</dt><dd>已透传</dd>
        </dl>
      </Card>
    </div>
  );
}
