import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { request } from '../lib/api';

export type LoginSurface = 'ops' | 'customer';

export interface Menu {
  title: string;
  path: string;
}

export interface Session {
  token?: string;
  user: { id: number; email: string; display_name: string; status?: string };
  user_type?: 'internal' | 'external';
  role: string;
  menus: Menu[];
}

export interface PhoneRegisterInput {
  phone: string;
  code: string;
  display_name?: string;
  email?: string;
}

interface AuthContextValue {
  session: Session | null;
  loading: boolean;
  error: string | null;
  login: (email: string, password: string, surface?: LoginSurface) => Promise<void>;
  loginByPhone: (phone: string, code: string) => Promise<void>;
  register: (input: PhoneRegisterInput) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState<string | null>(() => localStorage.getItem('token'));
  const [session, setSession] = useState<Session | null>(null);
  const [loading, setLoading] = useState(Boolean(token));
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!token) {
      setSession(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    request<Session>('/api/auth/session', {}, token)
      .then(next => setSession({ ...next, token }))
      .catch(() => {
        localStorage.removeItem('token');
        setToken(null);
      })
      .finally(() => setLoading(false));
  }, [token]);

  const login = useCallback(async (email: string, password: string, surface?: LoginSurface) => {
    setError(null);
    try {
      const next = await request<Session>('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email, password, surface })
      });
      if (!next.token) throw new Error('登录响应缺少令牌');
      const isOpsRole = next.user_type === 'internal';
      if (surface === 'ops' && !isOpsRole) throw new Error('该入口仅限内部运营人员使用');
      if (surface === 'customer' && isOpsRole) throw new Error('内部运营人员请使用专用入口登录');
      localStorage.setItem('token', next.token);
      setToken(next.token);
      setSession(next);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '登录失败');
      throw cause;
    }
  }, []);

  const loginByPhone = useCallback(async (phone: string, code: string) => {
    setError(null);
    try {
      const next = await request<Session>('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ phone, code, surface: 'customer' })
      });
      if (!next.token) throw new Error('登录响应缺少令牌');
      localStorage.setItem('token', next.token);
      setToken(next.token);
      setSession(next);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '登录失败');
      throw cause;
    }
  }, []);

  const register = useCallback(async (input: PhoneRegisterInput) => {
    setError(null);
    try {
      const next = await request<Session>('/api/auth/register', {
        method: 'POST',
        body: JSON.stringify(input)
      });
      if (!next.token) throw new Error('注册响应缺少令牌');
      localStorage.setItem('token', next.token);
      setToken(next.token);
      setSession(next);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '注册失败');
      throw cause;
    }
  }, []);

  const logout = useCallback(async () => {
    if (token) await request<void>('/api/auth/logout', { method: 'POST' }, token).catch(() => undefined);
    localStorage.removeItem('token');
    setToken(null);
    setSession(null);
  }, [token]);

  const value = useMemo(() => ({ session, loading, error, login, loginByPhone, register, logout }), [session, loading, error, login, loginByPhone, register, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) throw new Error('useAuth must be used within AuthProvider');
  return context;
}
