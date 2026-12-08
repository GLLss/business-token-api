import { lazy, Suspense, useEffect, useMemo, useState } from 'react';
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';
import {
  Icon,
  IconButton,
  OpsToastProvider,
  roleLabel,
  useToast
} from './components';
import OpsAuditPage from './OpsAudit';
import OpsDashboardPage from './OpsDashboard';
import OpsFinancePage from './OpsFinance';
import OpsModelsPage from './OpsModels';
import OpsOrganizationsPage from './OpsOrganizations';
const OpsCodingPlansPage = lazy(() => import('./OpsCodingPlans'));
const OpsTokenPlansPage = lazy(() => import('./OpsTokenPlans'));
import OpsRatiosPage from './OpsRatios';
import OpsSystemUsersPage from './OpsSystemUsers';
import OpsUsersPage from './OpsUsers';
import './ops.css';

const pageMeta: Record<string, { title: string; group: string; icon: 'overview' | 'models' | 'organizations' | 'users' | 'audit' | 'spark'; hint: string }> = {
  '/ops/overview': { title: '运营概览', group: '工作区', icon: 'overview', hint: '调用、客户与风险总览' },
  '/ops/organizations': { title: '客户管理', group: '客户管理', icon: 'organizations', hint: 'B端客户、专线与真实用户' },
  '/ops/users': { title: '用户管理', group: '客户管理', icon: 'users', hint: '账号、角色与批量操作' },
  '/ops/models': { title: '模型管理', group: '运营', icon: 'models', hint: '模型上下线、配额与路由' },
  '/ops/system-users': { title: '系统用户', group: '治理', icon: 'users', hint: '平台运营账号与角色权限' },
  '/ops/audit': { title: '审计日志', group: '治理', icon: 'audit', hint: '操作证据与变更记录' },
  '/ops/ratios': { title: '倍率管理', group: '运营', icon: 'spark', hint: '全局、组织与场景倍率版本' },
  '/ops/coding-plans': { title: 'Coding Plan', group: '运营', icon: 'spark', hint: '订阅套餐与三窗口公平使用' },
  '/ops/token-plans': { title: 'Token Plan', group: '运营', icon: 'spark', hint: '席位套餐与月度额度' },
  '/ops/finance': { title: '财务与对账', group: '治理', icon: 'spark', hint: '价格审批、账务与差异' }
};

export default function OpsWorkspace() {
  return <OpsToastProvider><OpsWorkspaceInner /></OpsToastProvider>;
}

function OpsWorkspaceInner() {
  const { session, logout } = useAuth();
  const notify = useToast();
  const location = useLocation();
  const navigate = useNavigate();
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('ops-sidebar-collapsed') === 'true');
  const [mobileOpen, setMobileOpen] = useState(false);
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [platformStatus, setPlatformStatus] = useState<'checking' | 'pass' | 'warn'>('checking');
  const menus = session?.menus ?? [];
  const current = pageMeta[location.pathname] ?? pageMeta['/ops/overview'];
  const grouped = useMemo(() => {
    const groups = new Map<string, typeof menus>();
    menus.forEach(menu => {
      const meta = pageMeta[menu.path];
      const name = meta?.group ?? '工作区';
      groups.set(name, [...(groups.get(name) ?? []), menu]);
    });
    return [...groups.entries()];
  }, [menus]);
  useEffect(() => {
    localStorage.setItem('ops-sidebar-collapsed', String(collapsed));
  }, [collapsed]);
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setUserMenuOpen(false);
        setMobileOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);
  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);
  useEffect(() => {
    let active = true;
    const check = () => request<{ status: string }>('/internal/health')
      .then(report => { if (active) setPlatformStatus(report.status === 'pass' ? 'pass' : 'warn'); })
      .catch(() => { if (active) setPlatformStatus('warn'); });
    void check();
    const timer = window.setInterval(check, 60_000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

  if (!session) return null;
  const token = session.token ?? '';
  const firstAllowed = menus[0]?.path ?? '/ops/overview';

  return (
    <div className={`ops-root${collapsed ? ' sidebar-collapsed' : ''}`}>
      <header className="ops-topbar">
        <div className="ops-topbar-left">
          <div className="ops-brand">
            <span className="ops-brand-symbol"><span /><span /></span>
            <div><strong>ARC</strong><span>AI Operations</span></div>
          </div>
          <IconButton label={mobileOpen ? '关闭导航' : '打开导航'} className="ops-mobile-menu" onClick={() => setMobileOpen(value => !value)}><Icon name="panel" size={17} /></IconButton>
        </div>
        <div className="ops-topbar-right">
          <span className="ops-env"><i />PROD</span>
          <div className="ops-menu-wrap">
            <IconButton label="通知" onClick={() => notify({ tone: 'neutral', title: '暂无新的高优先级通知', message: '待办事项已汇总在运营概览。' })}><Icon name="bell" size={16} /></IconButton>
          </div>
          <div className="ops-user-wrap">
            <button type="button" className="ops-user-trigger" onClick={() => setUserMenuOpen(value => !value)} aria-expanded={userMenuOpen}>
              <span className="ops-avatar">{session.user.display_name.slice(0, 1)}</span>
              <span><strong>{session.user.display_name}</strong><small>{roleLabel(session.role)}</small></span>
              <Icon name="chevronDown" size={12} />
            </button>
            {userMenuOpen && <div className="ops-popover ops-user-popover">
              <div><strong>{session.user.display_name}</strong><span>{session.user.email}</span></div>
              <button type="button" onClick={() => { setUserMenuOpen(false); navigate('/ops/audit'); }}><Icon name="audit" size={14} />查看我的审计</button>
              <button type="button" onClick={() => { setUserMenuOpen(false); void logout(); }}><Icon name="external" size={14} />退出登录</button>
            </div>}
          </div>
        </div>
      </header>

      <div className="ops-layout">
        {mobileOpen && <button type="button" className="ops-mobile-scrim" aria-label="关闭导航" onClick={() => setMobileOpen(false)} />}
        <aside className={`ops-sidebar${mobileOpen ? ' mobile-open' : ''}`}>
          <div className="ops-sidebar-top">
            <div className="ops-breadcrumb"><span>AI Operations</span><i>/</i><strong>{current.title}</strong></div>
            <IconButton label={collapsed ? '展开导航' : '折叠导航'} className="ops-desktop-menu" onClick={() => setCollapsed(value => !value)}><Icon name="panel" size={17} /></IconButton>
          </div>
          <nav aria-label="运营平台导航">
            {grouped.map(([group, items]) => (
              <section key={group}>
                <h2>{group}</h2>
                {items.map(menu => <NavLink key={menu.path} to={menu.path} title={menu.title}>
                  <Icon name={pageMeta[menu.path]?.icon ?? 'overview'} size={16} />
                  <span>{menu.title}</span>
                </NavLink>)}
              </section>
            ))}
          </nav>
          <div className="ops-sidebar-footer">
            <div className="ops-health-card">
              <span className="ops-health-orbit"><i /><i /><i /></span>
              <div><strong>{platformStatus === 'pass' ? '平台运行正常' : platformStatus === 'warn' ? '依赖状态异常' : '正在检查状态'}</strong><span>API · PostgreSQL · Redis</span></div>
            </div>
            <button type="button" className="ops-sidebar-version" onClick={() => notify({ tone: 'neutral', title: '环境信息', message: 'Production · v2026.12.04' })}>
              <span><Icon name="server" size={14} />Production</span>
              <small>v2026.12.04</small>
            </button>
          </div>
        </aside>

        <main className="ops-main" id="ops-main">
          <Routes>
            <Route path="overview" element={<OpsDashboardPage token={token} canManageModels={menus.some(menu => menu.path === '/ops/models')} />} />
            {menus.some(menu => menu.path === '/ops/models') && <Route path="models" element={<OpsModelsPage token={token} />} />}
            <Route path="organizations" element={<OpsOrganizationsPage token={token} />} />
            <Route path="ratios" element={<OpsRatiosPage token={token} role={session.role} />} />
            <Route path="coding-plans" element={<Suspense fallback={<div className="ops-page">加载 Coding Plan...</div>}><OpsCodingPlansPage key="coding-plans" token={token} role={session.role} /></Suspense>} />
            <Route path="token-plans" element={<Suspense fallback={<div className="ops-page">加载 Token Plan...</div>}><OpsTokenPlansPage key="token-plans" token={token} role={session.role} /></Suspense>} />
            <Route path="plans" element={<Navigate to="/ops/coding-plans" replace />} />
            <Route path="finance" element={<OpsFinancePage token={token} role={session.role} />} />
            {menus.some(menu => menu.path === '/ops/users') && <Route path="users" element={<OpsUsersPage token={token} />} />}
            {menus.some(menu => menu.path === '/ops/system-users') && <Route path="system-users" element={<OpsSystemUsersPage token={token} currentRole={session.role} currentUserID={session.user.id} currentUserType={session.user_type} />} />}
            <Route path="audit" element={<OpsAuditPage token={token} />} />
            <Route path="*" element={<Navigate to={firstAllowed} replace />} />
          </Routes>
        </main>
      </div>

    </div>
  );
}
