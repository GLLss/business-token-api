import { FormEvent, useState } from 'react';
import { Link } from 'react-router-dom';
import { useAuth, type LoginSurface } from '../auth/AuthContext';

const opsAccounts = [
  { label: '超级管理员', email: 'super@demo.test' },
  { label: '管理员', email: 'ops@demo.test' },
  { label: '财务运营', email: 'finance-ops@demo.test' }
];

const customerAccounts = [
  { label: '企业管理员', email: 'yf@demo.test' },
  { label: '企业成员', email: 'shulan@demo.test' },
  { label: '个人用户', email: 'user@demo.test' }
];

export default function Login({ mode = 'customer' }: { mode?: LoginSurface }) {
  const { login, loginByPhone, error } = useAuth();
  const isOps = mode === 'ops';
  const [loginMode, setLoginMode] = useState<'code' | 'password'>(isOps ? 'password' : 'code');
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [email, setEmail] = useState(isOps ? 'super@demo.test' : 'yf@demo.test');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [codeHint, setCodeHint] = useState('');
  const accounts = isOps ? opsAccounts : customerAccounts;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      if (loginMode === 'code') {
        if (!/^1\d{10}$/.test(phone.trim())) {
          setCodeHint('请输入 11 位手机号');
          return;
        }
        if (!/^\d{6}$/.test(code.trim())) {
          setCodeHint('请输入 6 位数字验证码');
          return;
        }
        await loginByPhone(phone.trim(), code.trim());
      } else {
        await login(email, password, mode);
      }
    } catch {
      // AuthContext 已记录错误。
    } finally {
      setSubmitting(false);
    }
  };

  const sendCode = () => {
    // 短信服务尚未接入：演示环境验证码可任意输入 6 位数字。
    setCodeHint('短信服务未接入，演示环境可直接输入任意 6 位数字作为验证码。');
  };

  const useAccount = (accountEmail: string) => {
    setLoginMode('password');
    setEmail(accountEmail);
    setPassword('Demo123!');
  };

  return (
    <main className="auth-page">
      <section className="auth-panel">
        <div className="auth-brand">
          <span className="brand-mark">ARC</span>
          <div><strong>ARC</strong><small>{isOps ? '运营控制台' : '客户控制台'}</small></div>
        </div>

        <div className="auth-heading">
          <span className="auth-mode">{isOps ? '内部运营入口' : '企业客户入口'}</span>
          <h1>{isOps ? '登录运营控制台' : '登录客户控制台'}</h1>
          <p>{isOps ? '处理客户、套餐、模型、财务与审计事务。' : '管理团队用量、套餐、API Key 与账单。'}</p>
        </div>

        <form className="auth-form" onSubmit={submit}>
          {!isOps && (
            <div className="auth-mode-tabs" role="tablist">
              <button type="button" role="tab" aria-selected={loginMode === 'code'} className={loginMode === 'code' ? 'is-active' : ''} onClick={() => { setLoginMode('code'); setCodeHint(''); }}>验证码登录</button>
              <button type="button" role="tab" aria-selected={loginMode === 'password'} className={loginMode === 'password' ? 'is-active' : ''} onClick={() => { setLoginMode('password'); setCodeHint(''); }}>密码登录</button>
            </div>
          )}
          {loginMode === 'code' ? (
            <>
              <label>
                <span>手机号</span>
                <input value={phone} onChange={event => setPhone(event.target.value)} maxLength={11} placeholder="11 位手机号" inputMode="numeric" required />
              </label>
              <label>
                <span>验证码</span>
                <div className="auth-code-row">
                  <input value={code} onChange={event => setCode(event.target.value.replace(/\D/g, ''))} maxLength={6} placeholder="6 位数字" inputMode="numeric" required />
                  <button type="button" className="auth-code-button" onClick={sendCode}>获取验证码</button>
                </div>
              </label>
              {codeHint && <p className="auth-hint">{codeHint}</p>}
            </>
          ) : (
            <>
              <label>
                <span>工作邮箱</span>
                <input type="email" value={email} onChange={event => setEmail(event.target.value)} autoComplete="username" required />
              </label>
              <label>
                <span>密码</span>
                <input type="password" value={password} onChange={event => setPassword(event.target.value)} autoComplete="current-password" placeholder="输入登录密码" required />
              </label>
            </>
          )}
          {loginMode === 'password' && error && <p className="auth-error">{error}</p>}
          {loginMode === 'code' && error && <p className="auth-error">{error}</p>}
          <button type="submit" disabled={submitting}>{submitting ? '正在验证身份…' : '进入控制台'}<span>→</span></button>
        </form>

        <div className="auth-accounts">
          <span>{isOps ? '演示账号' : '演示账号（密码登录）'}</span>
          <div>{accounts.map(account => <button type="button" key={account.email} onClick={() => useAccount(account.email)}>{account.label}<small>{account.email}</small></button>)}</div>
        </div>

        <footer>
          <span>{isOps ? '仅限授权人员访问' : '企业账号访问'}</span>
          <span>{isOps ? '账号密码认证' : <>账号密码认证 · <Link className="auth-link" to="/register">注册新账号</Link></>}</span>
        </footer>
      </section>

      <aside className="auth-aside" aria-label="平台说明">
        <header className="auth-aside-head">
          <span>{isOps ? '运营控制台' : '客户控制台'}</span>
          <span><i />服务正常</span>
        </header>
        <div className="auth-points">
          <h2>{isOps ? '把复杂运营，放进清晰的日常。' : '每一笔调用，都有清楚的去向。'}</h2>
          <div>
            <strong>01</strong>
            <p><span>统一视图</span>{isOps ? '客户、模型、套餐与风险在同一处处理。' : '用量、余额与套餐状态集中查看。'}</p>
          </div>
          <div>
            <strong>02</strong>
            <p><span>{isOps ? '变更可控' : '访问可控'}</span>{isOps ? '敏感操作经过审批并保留完整记录。' : '组织、成员与 API Key 权限边界清楚。'}</p>
          </div>
          <div>
            <strong>03</strong>
            <p><span>{isOps ? '账务可追' : '成本可追'}</span>{isOps ? '价格、账务和对账共享同一事实来源。' : '请求明细、模型价格与账单相互对应。'}</p>
          </div>
        </div>
        <footer>ARC Control Plane · v2026.12.04</footer>
      </aside>
    </main>
  );
}
