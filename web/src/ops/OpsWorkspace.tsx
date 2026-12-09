import { Suspense, lazy, useEffect, useMemo, useRef, useState } from 'react';
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { request } from '../lib/api';
import { Icon, IconButton, OpsToastProvider, roleLabel, useToast } from './components';
import OpsAuditPage from './OpsAudit';
import OpsDashboardPage from './OpsDashboard';
import OpsFinancePage from './OpsFinance';
import OpsModelsPage from './OpsModels';
import OpsOrganizationsPage from './OpsOrganizations';
const OpsCustomerSubscriptionsPage = lazy(() => import('./OpsCustomerSubscriptions'));
const OpsCodingPlansPage = lazy(() => import('./OpsCodingPlans'));
const OpsTokenPlansPage = lazy(() => import('./OpsTokenPlans'));
import OpsRatiosPage from './OpsRatios';
import OpsSystemUsersPage from './OpsSystemUsers';
import OpsUsersPage from './OpsUsers';
import './ops.css';
import './gateway.css';

type PageIcon = 'overview' | 'organizations' | 'users' | 'models' | 'audit' | 'spark' | 'calendar' | 'code' | 'link' | 'shield';

const pageMeta: Record<string, { title: string; group: string; icon: PageIcon; eyebrow: string }> = {
  '/ops/overview': { title: '运营概览', group: '工作区', icon: 'overview', eyebrow: 'Live operations' },
  '/ops/organizations': { title: '客户管理', group: '客户管理', icon: 'organizations', eyebrow: 'Customer portfolio' },
  '/ops/customer-subscriptions': { title: '客户订阅', group: '客户管理', icon: 'users', eyebrow: 'Customer subscriptions' },
  '/ops/users': { title: '用户管理', group: '客户管理', icon: 'users', eyebrow: 'Identity directory' },
  '/ops/models': { title: '模型管理', group: '运营', icon: 'models', eyebrow: 'Model infrastructure' },
  '/ops/ratios': { title: '活动管理', group: '运营', icon: 'calendar', eyebrow: 'Pricing calendar' },
  '/ops/coding-plans': { title: 'Coding Plan', group: '运营', icon: 'code', eyebrow: 'Subscription plans' },
  '/ops/token-plans': { title: 'Token Plan', group: '运营', icon: 'link', eyebrow: 'Seat plans' },
  '/ops/system-users': { title: '系统用户管理', group: '治理', icon: 'shield', eyebrow: 'Access governance' },
  '/ops/audit': { title: '设计日志', group: '治理', icon: 'audit', eyebrow: 'Change history' },
  '/ops/finance': { title: '财务与对账', group: '治理', icon: 'spark', eyebrow: 'Finance operations' }
};

const groupOrder = ['工作区', '客户管理', '运营', '治理'];

const notifications = [
  { icon: 'warning', text: '客户「海盐数据」剩余额度低于 15%，请及时跟进。', time: '12 分钟前' },
  { icon: 'check', text: 'Claude 4.5 渠道健康检查已完成，所有节点通过。', time: '38 分钟前' },
  { icon: 'spark', text: '新的 Coding Plan「Scale」已进入待审核队列。', time: '2 小时前' }
] as const;

export default function OpsWorkspace() {
  return <OpsToastProvider><OpsWorkspaceInner /></OpsToastProvider>;
}

function OpsWorkspaceInner() {
  const { session, logout } = useAuth();
  const notify = useToast();
  const location = useLocation();
  const navigate = useNavigate();
  const searchRef = useRef<HTMLInputElement>(null);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [notifyOpen, setNotifyOpen] = useState(false);
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [platformStatus, setPlatformStatus] = useState<'checking' | 'pass' | 'warn'>('checking');
  const menus = session?.menus ?? [];

  // Warm lazily-loaded page chunks while the browser is idle so the first
  // navigation renders immediately instead of the Suspense fallback.
  useEffect(() => {
    const warm = () => {
      void import('./OpsCustomerSubscriptions');
      void import('./OpsCodingPlans');
      void import('./OpsTokenPlans');
    };
    if (typeof window.requestIdleCallback === 'function') {
      const handle = window.requestIdleCallback(warm, { timeout: 3000 });
      return () => window.cancelIdleCallback(handle);
    }
    const timer = window.setTimeout(warm, 1200);
    return () => window.clearTimeout(timer);
  }, []);
  const grouped = useMemo(() => {
    const groups = new Map<string, typeof menus>();
    menus.forEach(menu => {
      const meta = pageMeta[menu.path];
      const name = meta?.group ?? '工作区';
      groups.set(name, [...(groups.get(name) ?? []), menu]);
    });
    return groupOrder.filter(group => groups.has(group)).map(group => [group, groups.get(group) ?? []] as const);
  }, [menus]);
  const searchResults = useMemo(() => menus
    .map(menu => ({
      path: menu.path,
      title: pageMeta[menu.path]?.title ?? menu.title,
      group: pageMeta[menu.path]?.group ?? '工作区'
    }))
    .filter(item => `${item.title} ${item.group} ${item.path}`.toLowerCase().includes(search.trim().toLowerCase()))
    .slice(0, 6), [menus, search]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMobileOpen(false);
        setNotifyOpen(false);
        setUserMenuOpen(false);
        setSearch('');
      }
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => setMobileOpen(false), [location.pathname]);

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
  const closeOverlays = () => {
    setMobileOpen(false);
    setNotifyOpen(false);
    setUserMenuOpen(false);
  };

  return (
    <div id="gateway-demo" className="ops-root">
      <div className={`gw-app${mobileOpen ? ' is-menu-open' : ''}`}>
        <header className="gw-topbar">
          <IconButton label={mobileOpen ? '关闭导航' : '打开导航'} className="gw-menu-toggle" onClick={() => { closeOverlays(); setMobileOpen(value => !value); }}>
            <Icon name="panel" size={17} />
          </IconButton>
          <div className="gw-brand gw-header-brand">
            <div className="gw-brand-mark"><Icon name="orbit" size={18} /></div>
            <div className="gw-brand-copy">
              <div className="gw-brand-name">LUMEN</div>
              <div className="gw-brand-sub">Model Gateway</div>
            </div>
          </div>
          <div className="gw-top-spacer" />
          <div className="gw-search-wrap">
            <label className="gw-search" htmlFor="gw-global-search">
              <Icon name="search" size={15} />
              <input
                id="gw-global-search"
                ref={searchRef}
                type="search"
                autoComplete="off"
                placeholder="搜索客户、模型、套餐..."
                aria-label="全局搜索"
                value={search}
                onChange={event => setSearch(event.target.value)}
              />
              <kbd>⌘ K</kbd>
            </label>
            {search.trim() && (
              <div className="gw-search-results">
                {searchResults.length ? searchResults.map(result => (
                  <button
                    className="gw-search-result"
                    type="button"
                    key={result.path}
                    onClick={() => { navigate(result.path); setSearch(''); }}
                  >
                    <Icon name={pageMeta[result.path]?.icon ?? 'overview'} size={15} />
                    <span>{result.title}</span>
                    <small>{result.group}</small>
                  </button>
                )) : <div className="gw-empty">没有找到相关结果</div>}
              </div>
            )}
          </div>
          <div className="gw-notify-wrap">
            <IconButton
              label="通知，3 条未读"
              aria-expanded={notifyOpen}
              onClick={() => { setUserMenuOpen(false); setNotifyOpen(value => !value); }}
            >
              <Icon name="bell" size={16} />
              <span className="gw-notify-dot" />
            </IconButton>
            {notifyOpen && (
              <div className="gw-popover">
                <div className="gw-popover-head">通知 <span>3 条未读</span></div>
                {notifications.map(item => (
                  <div className="gw-notice" key={item.text}>
                    <div className="gw-notice-icon"><Icon name={item.icon} size={14} /></div>
                    <div><div className="gw-notice-text">{item.text}</div><div className="gw-notice-time">{item.time}</div></div>
                  </div>
                ))}
              </div>
            )}
          </div>
          <div className="gw-profile-wrap">
            <button
              type="button"
              className="gw-profile"
              aria-expanded={userMenuOpen}
              onClick={() => { setNotifyOpen(false); setUserMenuOpen(value => !value); }}
            >
              <span className="gw-avatar coral">{session.user.display_name.slice(0, 1)}</span>
              <span className="gw-profile-text">
                <span className="gw-profile-name">{session.user.display_name}</span>
                <span className="gw-profile-role">{roleLabel(session.role)}</span>
              </span>
              <Icon name="chevronDown" size={13} />
            </button>
            {userMenuOpen && (
              <div className="gw-popover gw-user-popover">
                <div><strong>{session.user.display_name}</strong><span>{session.user.email}</span></div>
                <button type="button" onClick={() => { setUserMenuOpen(false); navigate('/ops/audit'); }}><Icon name="audit" size={14} />查看我的审计</button>
                <button type="button" onClick={() => { setUserMenuOpen(false); void logout(); }}><Icon name="external" size={14} />退出登录</button>
              </div>
            )}
          </div>
        </header>

        {mobileOpen && <button type="button" className="gw-sidebar-scrim" aria-label="关闭导航" onClick={() => setMobileOpen(false)} />}
        <aside className="gw-sidebar" aria-label="主导航">
          <div className="gw-env">
            <span><Icon name="server" size={14} />{platformStatus === 'pass' ? '生产环境' : '生产环境'}</span>
            <code>PROD</code>
          </div>
          <nav className="gw-nav" aria-label="运营平台导航">
            {grouped.map(([group, items]) => (
              <div className="gw-nav-group" key={group}>
                <div className="gw-nav-label">{group}</div>
                {items.map(menu => (
                  <NavLink
                    className={({ isActive }) => `gw-nav-button${isActive ? ' is-active' : ''}`}
                    to={menu.path}
                    title={menu.title}
                    key={menu.path}
                  >
                    <Icon name={pageMeta[menu.path]?.icon ?? 'overview'} size={16} />
                    <span>{pageMeta[menu.path]?.title ?? menu.title}</span>
                  </NavLink>
                ))}
              </div>
            ))}
          </nav>
          <div className="gw-sidebar-foot">
            <div className="gw-capacity">
              <div className="gw-capacity-head"><strong>企业资源池</strong><span>68%</span></div>
              <div className="gw-capacity-bar" role="progressbar" aria-label="企业资源池使用率" aria-valuenow={68} aria-valuemin={0} aria-valuemax={100}><i /></div>
              <div className="gw-capacity-sub"><span>6.8M / 10M RPM</span><span>本月</span></div>
            </div>
          </div>
        </aside>

        <main className="gw-main">
          <div className="gw-content">
            <Routes>
              <Route path="overview" element={<OpsDashboardPage token={token} canManageModels={menus.some(menu => menu.path === '/ops/models')} />} />
              {menus.some(menu => menu.path === '/ops/models') && <Route path="models" element={<OpsModelsPage token={token} />} />}
              <Route path="organizations" element={<OpsOrganizationsPage token={token} />} />
              {menus.some(menu => menu.path === '/ops/customer-subscriptions') && <Route path="customer-subscriptions" element={<Suspense fallback={<div className="gw-page">加载客户订阅...</div>}><OpsCustomerSubscriptionsPage token={token} role={session.role} /></Suspense>} />}
              <Route path="ratios" element={<OpsRatiosPage token={token} role={session.role} />} />
              <Route path="coding-plans" element={<Suspense fallback={<div className="gw-page">加载 Coding Plan...</div>}><OpsCodingPlansPage key="coding-plans" token={token} role={session.role} /></Suspense>} />
              <Route path="token-plans" element={<Suspense fallback={<div className="gw-page">加载 Token Plan...</div>}><OpsTokenPlansPage key="token-plans" token={token} role={session.role} /></Suspense>} />
              <Route path="plans" element={<Navigate to="/ops/coding-plans" replace />} />
              <Route path="finance" element={<OpsFinancePage token={token} role={session.role} />} />
              {menus.some(menu => menu.path === '/ops/users') && <Route path="users" element={<OpsUsersPage token={token} />} />}
              {menus.some(menu => menu.path === '/ops/system-users') && <Route path="system-users" element={<OpsSystemUsersPage token={token} currentRole={session.role} currentUserID={session.user.id} currentUserType={session.user_type} />} />}
              <Route path="audit" element={<OpsAuditPage token={token} />} />
              <Route path="*" element={<Navigate to={firstAllowed} replace />} />
            </Routes>
          </div>
        </main>
      </div>
    </div>
  );
}
