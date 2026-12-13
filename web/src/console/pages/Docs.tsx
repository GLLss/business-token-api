import { Icon } from '../../ops/components';

export default function DocsPage({ token }: { token: string }) {
  void token;
  return (
    <div className="gw-page console-page">
      <div className="gw-user-grid">
        <section className="gw-panel">
          <div className="gw-panel-head"><div><div className="gw-panel-title">快速开始</div><div className="gw-panel-subtitle">Node.js / TypeScript 示例</div></div><span className="gw-status-badge">兼容 OpenAI</span></div>
          <div style={{ padding: 16 }}>
            <pre className="gw-code-block">{`import OpenAI from "openai";

const client = new OpenAI({
  apiKey: process.env.LUMEN_API_KEY,
  baseURL: "https://你的网关域名/v1",
});

const res = await client.chat.completions.create({
  model: "glm-5.4",
  messages: [{ role: "user", content: "解释模型网关的路由策略" }],
});`}</pre>
          </div>
        </section>
        <section className="gw-panel">
          <div className="gw-panel-head"><div><div className="gw-panel-title">核心接口</div><div className="gw-panel-subtitle">REST · Streaming · Files</div></div></div>
          <div className="gw-model-list">
            <EndpointRow path="POST /v1/chat/completions" usage="对话推理" percent={100} />
            <EndpointRow path="POST /v1/embeddings" usage="向量生成" percent={68} />
            <EndpointRow path="GET /v1/models" usage="可用模型" percent={82} />
          </div>
          <div className="gw-model-foot"><span>支持 <strong>SSE</strong> 流式</span><span>稳定错误码与幂等语义</span></div>
        </section>
      </div>
      <div className="gw-data-panel">
        <div className="gw-table-wrap">
          <table className="gw-table">
            <thead><tr><th>文档</th><th>说明</th><th>适用场景</th><th>更新时间</th></tr></thead>
            <tbody>
              <tr><td><strong>接入指南</strong></td><td>创建 API Key、配置 Base URL 与鉴权头</td><td>首次接入</td><td>2026-12-05</td></tr>
              <tr><td><strong>流式调用</strong></td><td>使用 SSE 接收增量 Token 与工具事件</td><td>Agent / Chat</td><td>2026-12-04</td></tr>
              <tr><td><strong>限流说明</strong></td><td>TPS / RPM / TPM 与套餐权益的优先级</td><td>容量设计</td><td>2026-11-29</td></tr>
              <tr><td><strong>错误码</strong></td><td>429、401、500 的处理与重试策略</td><td>生产可用性</td><td>2026-11-21</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

function EndpointRow({ path, usage, percent }: { path: string; usage: string; percent: number }) {
  return (
    <div className="gw-model-row">
      <div className="gw-model-row-top"><span className="gw-model-name"><Icon name="link" size={13} /> {path}</span><span className="gw-model-value">{usage}</span></div>
      <div className="gw-track" role="progressbar" aria-label={`${path} 推荐指数`} aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${percent}%` }} /></div>
    </div>
  );
}
