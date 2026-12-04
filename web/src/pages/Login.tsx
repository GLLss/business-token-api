import { FormEvent, useState } from 'react';
import { useAuth } from '../auth/AuthContext';

export default function Login() {
  const { login, error } = useAuth();
  const [email, setEmail] = useState('admin@demo.test');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      await login(email, password);
    } catch {
      // AuthContext 已记录错误。
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="login-page">
      <form className="login-card" onSubmit={submit}>
        <h1>Token Gateway Console</h1>
        <p className="muted">登录组织控制台</p>
        <label>
          邮箱
          <input type="email" value={email} onChange={event => setEmail(event.target.value)} autoComplete="username" required />
        </label>
        <label>
          密码
          <input type="password" value={password} onChange={event => setPassword(event.target.value)} autoComplete="current-password" required />
        </label>
        {error && <p className="form-error">{error}</p>}
        <button type="submit" className="primary" disabled={submitting}>{submitting ? '登录中' : '登录'}</button>
      </form>
    </main>
  );
}
