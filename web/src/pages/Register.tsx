import { FormEvent, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';

export default function Register() {
  const { register, error } = useAuth();
  const navigate = useNavigate();
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState('');

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (password.length < 8) {
      setFormError('密码至少需要 8 个字符');
      return;
    }
    if (password !== confirm) {
      setFormError('两次输入的密码不一致');
      return;
    }
    setFormError('');
    setSubmitting(true);
    try {
      await register(email, password, displayName);
      navigate('/console/overview', { replace: true });
    } catch {
      // AuthContext 已记录错误。
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="auth-page">
      <section className="auth-panel">
        <div className="auth-brand">
          <span className="brand-mark">ARC</span>
          <div><strong>ARC</strong><small>客户控制台</small></div>
        </div>

        <div className="auth-heading">
          <span className="auth-mode">注册企业账号</span>
          <h1>创建你的控制台账号</h1>
          <p>注册后即可创建 API Key、查看用量；组织席位由企业管理员统一分配。</p>
        </div>

        <form className="auth-form" onSubmit={submit}>
          <label>
            <span>姓名 / 昵称</span>
            <input value={displayName} onChange={event => setDisplayName(event.target.value)} maxLength={64} placeholder="例如：张三" required />
          </label>
          <label>
            <span>工作邮箱</span>
            <input type="email" value={email} onChange={event => setEmail(event.target.value)} autoComplete="username" placeholder="you@company.com" required />
          </label>
          <label>
            <span>密码（至少 8 位）</span>
            <input type="password" value={password} onChange={event => setPassword(event.target.value)} autoComplete="new-password" minLength={8} required />
          </label>
          <label>
            <span>确认密码</span>
            <input type="password" value={confirm} onChange={event => setConfirm(event.target.value)} autoComplete="new-password" required />
          </label>
          {(formError || error) && <p className="auth-error">{formError || error}</p>}
          <button type="submit" disabled={submitting}>{submitting ? '正在创建账号…' : '创建账号'}<span>→</span></button>
        </form>

        <div className="auth-accounts">
          <span>已有账号？</span>
          <div><Link className="auth-link" to="/login">返回登录</Link></div>
        </div>

        <footer><span>个人与企业均可注册</span><span>加入组织需管理员分配席位</span></footer>
      </section>

      <aside className="auth-aside" aria-label="平台说明">
        <header className="auth-aside-head">
          <span>客户控制台</span>
          <span><i />服务正常</span>
        </header>
        <div className="auth-points">
          <h2>注册只是开始，席位让协作清晰。</h2>
          <div>
            <strong>01</strong>
            <p><span>自主注册</span>邮箱密码即可创建账号，无需等待邀请。</p>
          </div>
          <div>
            <strong>02</strong>
            <p><span>席位协作</span>企业管理员按订阅额度给成员分配 Coding / Token 席位。</p>
          </div>
          <div>
            <strong>03</strong>
            <p><span>用量透明</span>每个席位的额度、用量与限流都可在控制台查看。</p>
          </div>
        </div>
        <footer>ARC Control Plane · v2026.12.04</footer>
      </aside>
    </main>
  );
}
