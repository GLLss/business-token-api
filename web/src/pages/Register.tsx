import { FormEvent, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';

export default function Register() {
  const { register, error } = useAuth();
  const navigate = useNavigate();
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState('');

  const sendCode = () => {
    // 短信服务尚未接入：演示环境验证码可任意输入 6 位数字。
    setFormError('短信服务未接入，演示环境可直接输入任意 6 位数字作为验证码。');
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!/^1\d{10}$/.test(phone.trim())) {
      setFormError('请输入 11 位手机号');
      return;
    }
    if (!/^\d{6}$/.test(code.trim())) {
      setFormError('请输入 6 位数字验证码');
      return;
    }
    setFormError('');
    setSubmitting(true);
    try {
      await register({ phone: phone.trim(), code: code.trim(), display_name: displayName.trim() || undefined, email: email.trim() || undefined });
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
          <span className="auth-mode">注册平台账号</span>
          <h1>手机验证码注册</h1>
          <p>邮箱为选填；若企业管理员已为你分配席位，注册后将自动关联组织与席位。</p>
        </div>

        <form className="auth-form" onSubmit={submit}>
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
          <label>
            <span>姓名 / 昵称（选填）</span>
            <input value={displayName} onChange={event => setDisplayName(event.target.value)} maxLength={64} placeholder="不填则使用手机号" />
          </label>
          <label>
            <span>邮箱（选填）</span>
            <input type="email" value={email} onChange={event => setEmail(event.target.value)} autoComplete="username" placeholder="you@company.com" />
          </label>
          {(formError || error) && <p className="auth-error">{formError || error}</p>}
          <button type="submit" disabled={submitting}>{submitting ? '正在创建账号…' : '创建账号'}<span>→</span></button>
        </form>

        <div className="auth-accounts">
          <span>已有账号？</span>
          <div><Link className="auth-link" to="/login">返回登录</Link></div>
        </div>

        <footer><span>手机号全局唯一</span><span>席位由企业管理员分配</span></footer>
      </section>

      <aside className="auth-aside" aria-label="平台说明">
        <header className="auth-aside-head">
          <span>客户控制台</span>
          <span><i />服务正常</span>
        </header>
        <div className="auth-points">
          <h2>手机号即账号，注册后自动关联席位。</h2>
          <div>
            <strong>01</strong>
            <p><span>验证码注册</span>手机号 + 验证码即可完成注册，邮箱选填。</p>
          </div>
          <div>
            <strong>02</strong>
            <p><span>自动关联</span>管理员分配席位时若手机号尚未注册，注册后自动归入组织。</p>
          </div>
          <div>
            <strong>03</strong>
            <p><span>企业内身份</span>同一账号在不同企业可使用不同的姓名与邮箱展示。</p>
          </div>
        </div>
        <footer>ARC Control Plane · v2026.12.04</footer>
      </aside>
    </main>
  );
}
