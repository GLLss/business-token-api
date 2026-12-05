import { FormEvent, useState } from 'react';
import { useAuth, type LoginSurface } from '../auth/AuthContext';

const opsAccounts = [
  { label: '超级管理员', email: 'super@demo.test' },
  { label: '管理员', email: 'ops@demo.test' },
  { label: '财务运营', email: 'finance-ops@demo.test' }
];

const customerAccounts = [
  { label: 'B端客户管理员', email: 'yf@demo.test' },
  { label: 'B端客户成员', email: 'shulan@demo.test' },
  { label: '个人用户', email: 'user@demo.test' }
];

export default function Login({ mode = 'customer' }: { mode?: LoginSurface }) {
  const { login, error } = useAuth();
  const isOps = mode === 'ops';
  const [email, setEmail] = useState(isOps ? 'super@demo.test' : 'yf@demo.test');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const accounts = isOps ? opsAccounts : customerAccounts;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      await login(email, password, mode);
    } catch {
      // AuthContext 已记录错误。
    } finally {
      setSubmitting(false);
    }
  };
  const useAccount = (accountEmail: string) => {
    setEmail(accountEmail);
    setPassword('Demo123!');
  };

  return (
    <main className="ops-login">
      <section className="ops-login-panel">
        <div className="ops-login-brand">
          <span className="ops-login-symbol"><i /><i /></span>
          <div><strong>ARC</strong><span>{isOps ? 'AI Operations Console' : 'AI Developer Console'}</span></div>
        </div>
        <div className="ops-login-heading">
          <span className="ops-login-env"><i />{isOps ? 'Production' : 'Customer Portal'}</span>
          <h1>{isOps ? '登录内部运营控制台' : '登录客户控制台'}</h1>
          <p>{isOps ? '模型、组织、用户与审计的统一操作入口。' : '用量、额度、API Key 与账单的自助管理入口。'}</p>
        </div>
        <form onSubmit={submit}>
          <label>
            <span>工作邮箱</span>
            <input type="email" value={email} onChange={event => setEmail(event.target.value)} autoComplete="username" required />
          </label>
          <label>
            <span>密码</span>
            <input type="password" value={password} onChange={event => setPassword(event.target.value)} autoComplete="current-password" placeholder="输入登录密码" required />
          </label>
          {error && <p className="ops-login-error">{error}</p>}
          <button type="submit" disabled={submitting}>{submitting ? '正在验证身份…' : '进入控制台'}<span>→</span></button>
        </form>
        <div className="ops-login-accounts">
          <span>演示身份</span>
          <div>{accounts.map(account => <button type="button" key={account.email} onClick={() => useAccount(account.email)}>{account.label}<small>{account.email}</small></button>)}</div>
        </div>
        <footer><span>{isOps ? '仅限授权人员访问' : '企业账号访问'}</span><span>账号密码认证</span></footer>
      </section>
      <aside className="ops-login-status" aria-label="平台状态">
        <header><span>ACCESS CONTROL</span><span><i />{isOps ? 'PRIVATE ACCESS' : 'CUSTOMER ACCESS'}</span></header>
        <div className="ops-login-policy">
          <span>ACCESS POLICY</span>
          <div><strong>网络边界</strong><p>{isOps ? '生产环境仅允许内网、VPN 或受控零信任入口访问。' : '客户控制台通过受控公网入口访问，数据按组织隔离。'}</p></div>
          <div><strong>身份认证</strong><p>运营账号与企业客户账号使用不同角色和会话上下文。</p></div>
          <div><strong>变更控制</strong><p>{isOps ? '价格、配置和资金处置保留提交、审批与发布记录。' : '套餐、额度与账单变更记录完整的操作来源。'}</p></div>
          <div><strong>操作审计</strong><p>敏感操作写入不可由前端修改的审计日志。</p></div>
        </div>
        <div className="ops-login-roles">
          <span>ROLE BOUNDARIES</span>
          {isOps ? (
            <>
              <div><strong>超级管理员</strong><small>账号、角色、审批策略与全局配置</small></div>
              <div><strong>管理员</strong><small>客户、模型、路由、发布与审计查询</small></div>
              <div><strong>财务运营</strong><small>价格审批、账务、对账与冲正</small></div>
            </>
          ) : (
            <>
              <div><strong>企业管理员</strong><small>组织用量、额度、成员与 API Key 治理</small></div>
              <div><strong>企业用户</strong><small>个人用量、请求明细与 API Key 使用</small></div>
            </>
          )}
        </div>
        <footer>{isOps ? 'AI Operations Control Plane · v2026.12.04' : 'AI Developer Console · v2026.12.04'}</footer>
      </aside>
    </main>
  );
}
