import { useEffect, useMemo, useState } from 'react';
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { Icon, OpsToastProvider, useToast, type IconName } from '../ops/components';
import type { Session } from '../auth/AuthContext';
import { request } from '../lib/api';
import '../ops/gateway.css';
import '../ops/ops.css';
import type { ConsolePlanOverview, PlanWindow } from './types';
import ApiUsagePage from './pages/ApiUsage';
import PlanManagementPage from './pages/PlanManagement';
import MyPlanPage from './pages/MyPlan';
import PlanUsagePage from './pages/PlanUsage';
import SeatManagementPage from './pages/SeatManagement';
import DocsPage from './pages/Docs';
import ConsoleOverviewPage from './pages/ConsoleOverview';

type ModuleKey = 'root' | 'api' | 'coding' | 'token';

interface PageDef {
  path: string;
  title: string;
  group: string;
  icon: IconName;
  module: ModuleKey;
  element: JSX.Element;
}

export default function ConsoleWorkspace({ token, session, onLogout }: {
  token: string;
  session: Session;
  onLogout: () => void;
}) {
  return (
    <OpsToastProvider>
      <ConsoleWorkspaceInner token={token} session={session} onLogout={onLogout} />
    </OpsToastProvider>
  );
}

function ConsoleWorkspaceInner({ token, session, onLogout }: {
  token: string;
  session: Session;
  onLogout: () => void;
}) {
  const notify = useToast();
  const location = useLocation();
  const navigate = useNavigate();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [rootNav, setRootNav] = useState(false);
  const [capacity, setCapacity] = useState<{ percent: number; used: string; total: string } | null>(null);

  const pages: PageDef[] = useMemo(() => [
    { path: 'overview', title: '用户控制台', group: '用户控制台', icon: 'command', module: 'root', element: <ConsoleOverviewPage session={session} /> },
    { path: 'api-usage', title: '用量统计', group: 'API接入', icon: 'activity', module: 'api', element: <ApiUsagePage token={token} /> },
    { path: 'coding-plans', title: '套餐管理', group: 'Coding Plan', icon: 'code', module: 'coding', element: <PlanManagementPage token={token} planType="coding_plan" label="Coding Plan" /> },
    { path: 'coding-my-plan', title: '我的套餐', group: 'Coding Plan', icon: 'users', module: 'coding', element: <MyPlanPage token={token} planType="coding_plan" label="Coding Plan" /> },
    { path: 'coding-usage', title: '用量统计', group: 'Coding Plan', icon: 'binary', module: 'coding', element: <PlanUsagePage token={token} planType="coding_plan" label="Coding Plan" /> },
    { path: 'token-plans', title: '套餐管理', group: 'Token Plan', icon: 'code', module: 'token', element: <PlanManagementPage token={token} planType="token_plan" label="Token Plan" /> },
    { path: 'token-my-plan', title: '我的套餐', group: 'Token Plan', icon: 'users', module: 'token', element: <MyPlanPage token={token} planType="token_plan" label="Token Plan" /> },
    { path: 'token-usage', title: '用量统计', group: 'Token Plan', icon: 'binary', module: 'token', element: <PlanUsagePage token={token} planType="token_plan" label="Token Plan" /> },
    { path: 'coding-seats', title: '席位分配', group: 'Coding Plan', icon: 'users', module: 'coding', element: <SeatManagementPage token={token} planType="coding_plan" label="Coding Plan" /> },
    { path: 'token-seats', title: '席位分配', group: 'Token Plan', icon: 'users', module: 'token', element: <SeatManagementPage token={token} planType="token_plan" label="Token Plan" /> },
    { path: 'docs', title: '开发文档', group: '用户控制台', icon: 'audit', module: 'root', element: <DocsPage token={token} /> }
  ], [session, token]);

  const active = pages.find(page => location.pathname.endsWith(`/${page.path}`)) ?? pages[0];
  const activeModule: ModuleKey = active.module === 'root' ? 'root' : active.module;
  const rootItems: Array<{ module: Exclude<ModuleKey, 'root'>; icon: IconName; title: string; path: string }> = [
    { module: 'api', icon: 'activity', title: 'API接入', path: 'api-usage' },
    { module: 'coding', icon: 'code', title: 'Coding Plan', path: 'coding-plans' },
    { module: 'token', icon: 'link', title: 'Token Plan', path: 'token-plans' }
  ];

  useEffect(() => {
    setMobileOpen(false);
    setRootNav(false);
  }, [location.pathname]);

  useEffect(() => {
    let cancelled = false;
    request<{ item: ConsolePlanOverview }>('/api/console/plan?plan_type=coding_plan', {}, token)
      .then(result => {
        if (cancelled) return;
        const windows = result.item?.windows ?? [];
        const monthly = windows.find(window => window.period_type === 'monthly') ?? windows[windows.length - 1];
        if (!monthly || monthly.total_micro <= 0) {
          setCapacity({ percent: 0, used: '0', total: '0' });
          return;
        }
        const used = monthly.total_micro - monthly.remaining_micro;
        setCapacity({
          percent: Math.min(100, Math.round((used / monthly.total_micro) * 100)),
          used: formatCompact(used / 1_000_000),
          total: formatCompact(monthly.total_micro / 1_000_000)
        });
      })
      .catch(() => setCapacity({ percent: 0, used: '0', total: '0' }));
    return () => { cancelled = true; };
  }, [token]);

  const goModule = (item: { module: Exclude<ModuleKey, 'root'>; path: string }) => {
    navigate(`/console/${item.path}`);
  };

  const showRootNav = rootNav || active.module === 'root';
  const sidebar = (
    <nav className="gw-nav" aria-label="用户控制台主导航">
      {showRootNav ? (
        <div className="gw-nav-group">
          <div className="gw-nav-label">用户控制台</div>
          {rootItems.map(item => (
            <button key={item.module} className="gw-nav-button" type="button" onClick={() => { setRootNav(false); goModule(item); }}>
              <Icon name={item.icon} size={16} />
              <span>{item.title}</span>
            </button>
          ))}
          <NavLink className={({ isActive }) => `gw-nav-button${isActive ? ' is-active' : ''}`} to="/console/docs" onClick={() => setRootNav(false)}>
            <Icon name="audit" size={16} />
            <span>开发文档</span>
          </NavLink>
        </div>
      ) : (
        <div className="gw-nav-group">
          <button className="gw-module-back" type="button" onClick={() => setRootNav(true)} title="返回模块列表">
            <Icon name="chevronDown" size={14} />
            <span>{active.group}</span>
          </button>
          <div className="gw-nav-group">
            <div className="gw-nav-label">{active.group === 'API接入' ? 'API接入' : '团队套餐'}</div>
            {pages.filter(page => page.module === activeModule).map(page => (
              <NavLink key={page.path} className={({ isActive }) => `gw-nav-button${isActive ? ' is-active' : ''}`} to={`/console/${page.path}`}>
                <Icon name={page.icon} size={16} />
                <span>{page.title}</span>
              </NavLink>
            ))}
          </div>
        </div>
      )}
    </nav>
  );

  return (
    <div id="gateway-demo">
      <div className={`gw-app${mobileOpen ? ' is-menu-open' : ''}${collapsed ? ' is-sidebar-collapsed' : ''}`}>
      <header className="gw-topbar">
        <button className="gw-icon-button gw-menu-toggle" type="button" aria-label="打开导航" onClick={() => setMobileOpen(value => !value)}>
          <Icon name="panel" size={16} />
        </button>
        <div className="gw-brand">
          <span className="gw-brand-mark"><Icon name="command" size={18} /></span>
          <span className="gw-brand-copy">
            <span className="gw-brand-name">LUMEN</span>
            <span className="gw-brand-sub">MODEL GATEWAY</span>
          </span>
        </div>
        <div className="gw-topbar-spacer" />
        {session.role.startsWith('ops_') && (
          <button className="gw-button" type="button" onClick={() => navigate('/ops/overview')}>
            <Icon name="server" size={14} /> 运营后台
          </button>
        )}
        <button className="gw-icon-button" type="button" aria-label="通知" onClick={() => notify({ tone: 'neutral', title: '暂无新通知', message: '告警与系统通知会显示在这里。' })}>
          <Icon name="bell" size={15} />
        </button>
        <div className="gw-user-menu-wrap">
          <button className="gw-side-user gw-user-menu-trigger" type="button" onClick={() => setUserMenuOpen(value => !value)} aria-haspopup="menu" aria-expanded={userMenuOpen}>
            <span className="gw-avatar">{session.user.display_name.slice(0, 1)}</span>
            <span className="gw-side-user-name">{session.user.display_name}</span>
            <Icon name="chevronDown" size={13} />
          </button>
          {userMenuOpen && (
            <>
              <div className="gw-user-menu-overlay" onClick={() => setUserMenuOpen(false)} />
              <div className="gw-user-menu" role="menu">
                <div className="gw-user-menu-head">
                  <strong>{session.user.display_name}</strong>
                  <small>{session.user.email}</small>
                </div>
                {session.role.startsWith('ops_') && (
                  <button className="gw-user-menu-item" type="button" role="menuitem" onClick={() => { setUserMenuOpen(false); navigate('/ops/overview'); }}>
                    <Icon name="server" size={14} /> 运营后台
                  </button>
                )}
                <button className="gw-user-menu-item is-danger" type="button" role="menuitem" onClick={onLogout}>
                  <Icon name="close" size={14} /> 退出登录
                </button>
              </div>
            </>
          )}
        </div>
      </header>

      {mobileOpen && <button type="button" className="gw-sidebar-scrim" aria-label="关闭导航" onClick={() => setMobileOpen(false)} />}
      <aside className={`gw-sidebar${mobileOpen ? ' is-open' : ''}`}>
        {sidebar}
        <div className="gw-sidebar-foot">
          <button className="gw-module-back" type="button" onClick={() => setCollapsed(true)}>
            <Icon name="panel" size={14} />
            <span>收起侧边栏</span>
          </button>
          <div className="gw-capacity">
            <div className="gw-capacity-head"><strong>本月套餐用量</strong><span>{capacity ? `${capacity.percent}%` : '—'}</span></div>
            <div className="gw-capacity-bar" role="progressbar" aria-label="本月套餐用量" aria-valuenow={capacity?.percent ?? 0} aria-valuemin={0} aria-valuemax={100}><i style={{ width: `${capacity?.percent ?? 0}%` }} /></div>
            <div className="gw-capacity-sub"><span>{capacity ? `${capacity.used} / ${capacity.total} Credits` : '同步中'}</span><span>本月</span></div>
          </div>
        </div>
      </aside>
      {collapsed && (
        <button className="gw-sidebar-expand" type="button" aria-label="展开侧边栏" onClick={() => setCollapsed(false)}>
          <Icon name="panel" size={16} />
        </button>
      )}

      <main className="gw-main">
        <div className="gw-content">
          <Routes>
            {pages.map(page => <Route key={page.path} path={page.path} element={page.element} />)}
            <Route index element={<Navigate to="overview" replace />} />
            <Route path="*" element={<Navigate to="overview" replace />} />
          </Routes>
        </div>
      </main>
      </div>
    </div>
  );
}

function formatCompact(value: number): string {
  if (value >= 100_000_000) return `${(value / 100_000_000).toFixed(1)}亿`;
  if (value >= 10_000) return `${(value / 10_000).toFixed(1)}万`;
  return value.toFixed(0);
}

export function formatMicroCredits(value: number): string {
  const credits = value / 1_000_000;
  if (credits >= 10_000) return `${(credits / 10_000).toFixed(2)}万`;
  if (credits >= 1) return credits.toFixed(0);
  return credits.toFixed(2);
}

export function windowLabel(periodType: string): string {
  switch (periodType) {
    case 'five_hour': return '5 小时额度';
    case 'weekly': return '周额度';
    case 'monthly': return '月额度';
    default: return periodType;
  }
}

export function windowIcon(periodType: string): IconName {
  return periodType === 'five_hour' ? 'clock' : 'calendar';
}
