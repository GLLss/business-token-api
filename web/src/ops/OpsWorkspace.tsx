import { useEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react';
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
import OpsUsersPage from './OpsUsers';
import './ops.css';

const pageMeta: Record<string, { title: string; group: string; icon: 'overview' | 'models' | 'organizations' | 'users' | 'audit' | 'spark'; hint: string }> = {
  '/ops/overview': { title: '运营概览', group: '工作区', icon: 'overview', hint: '调用、客户与风险总览' },
  '/ops/organizations': { title: '客户管理', group: '客户管理', icon: 'organizations', hint: 'B端客户、专线与真实用户' },
  '/ops/users': { title: '用户管理', group: '客户管理', icon: 'users', hint: '账号、角色与批量操作' },
  '/ops/models': { title: '模型管理', group: '运营', icon: 'models', hint: '模型上下线、配额与路由' },
  '/ops/audit': { title: '审计日志', group: '治理', icon: 'audit', hint: '操作证据与变更记录' },
  '/ops/finance': { title: '财务与对账', group: '治理', icon: 'spark', hint: '价格审批、账务与差异' }
};

type Theme = 'dark' | 'light';

function readTheme(): Theme {
  const stored = localStorage.getItem('ops-theme');
  if (stored === 'light' || stored === 'dark') return stored;
  return 'dark';
}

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
  const [theme, setTheme] = useState<Theme>(readTheme);
  const [commandOpen, setCommandOpen] = useState(false);
  const [commandQuery, setCommandQuery] = useState('');
  const [commandIndex, setCommandIndex] = useState(0);
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [platformStatus, setPlatformStatus] = useState<'checking' | 'pass' | 'warn'>('checking');
  const commandInput = useRef<HTMLInputElement>(null);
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
  const commandItems = useMemo(() => {
    const query = commandQuery.trim().toLowerCase();
    const pages = menus.map(menu => ({
      id: menu.path,
      label: menu.title,
      hint: pageMeta[menu.path]?.hint ?? '打开工作区',
      icon: pageMeta[menu.path]?.icon ?? 'overview' as const,
      run: () => navigate(menu.path)
    }));
    const actions = [
      {
        id: 'theme',
        label: theme === 'dark' ? '切换到浅色模式' : '切换到深色模式',
        hint: '外观',
        icon: theme === 'dark' ? 'sun' as const : 'moon' as const,
        run: () => setTheme(value => value === 'dark' ? 'light' : 'dark')
      },
      {
        id: 'sidebar',
        label: collapsed ? '展开侧边导航' : '折叠侧边导航',
        hint: '布局',
        icon: 'panel' as const,
        run: () => setCollapsed(value => !value)
      }
    ];
    return [...pages, ...actions].filter(item => !query || `${item.label} ${item.hint}`.toLowerCase().includes(query));
  }, [commandQuery, menus, navigate, theme, collapsed]);

  useEffect(() => {
    localStorage.setItem('ops-theme', theme);
  }, [theme]);
  useEffect(() => {
    localStorage.setItem('ops-sidebar-collapsed', String(collapsed));
  }, [collapsed]);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setCommandOpen(value => !value);
      }
      if (event.key === 'Escape') {
        setCommandOpen(false);
        setUserMenuOpen(false);
        setMobileOpen(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  useEffect(() => {
    if (commandOpen) {
      setCommandQuery('');
      setCommandIndex(0);
      window.setTimeout(() => commandInput.current?.focus(), 0);
    }
  }, [commandOpen]);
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

  const onCommandKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setCommandIndex(index => Math.min(commandItems.length - 1, index + 1));
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      setCommandIndex(index => Math.max(0, index - 1));
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      commandItems[commandIndex]?.run();
      setCommandOpen(false);
    }
  };

  return (
    <div className={`ops-root${collapsed ? ' sidebar-collapsed' : ''}`} data-theme={theme}>
      <header className="ops-topbar">
        <div className="ops-topbar-left">
          <IconButton label={mobileOpen ? '关闭导航' : '打开导航'} className="ops-mobile-menu" onClick={() => setMobileOpen(value => !value)}><Icon name="panel" size={17} /></IconButton>
          <IconButton label={collapsed ? '展开导航' : '折叠导航'} className="ops-desktop-menu" onClick={() => setCollapsed(value => !value)}><Icon name="panel" size={17} /></IconButton>
          <div className="ops-breadcrumb"><span>AI Operations</span><i>/</i><strong>{current.title}</strong></div>
        </div>
        <button type="button" className="ops-command-trigger" onClick={() => setCommandOpen(true)}>
          <Icon name="search" size={14} />
          <span>搜索客户、请求或跳转页面</span>
          <kbd><Icon name="command" size={11} />K</kbd>
        </button>
        <div className="ops-topbar-right">
          <span className="ops-env"><i />PROD</span>
          <IconButton label={theme === 'dark' ? '切换浅色模式' : '切换深色模式'} onClick={() => setTheme(value => value === 'dark' ? 'light' : 'dark')}><Icon name={theme === 'dark' ? 'sun' : 'moon'} size={16} /></IconButton>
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
          <div className="ops-brand">
            <span className="ops-brand-symbol"><span /><span /></span>
            <div><strong>ARC</strong><span>AI Operations</span></div>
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
            <Route path="finance" element={<OpsFinancePage token={token} role={session.role} />} />
            {menus.some(menu => menu.path === '/ops/users') && <Route path="users" element={<OpsUsersPage token={token} currentRole={session.role} currentUserID={session.user.id} currentUserType={session.user_type} />} />}
            <Route path="audit" element={<OpsAuditPage token={token} />} />
            <Route path="*" element={<Navigate to={firstAllowed} replace />} />
          </Routes>
        </main>
      </div>

      {commandOpen && (
        <div className="ops-command-backdrop" onMouseDown={event => { if (event.target === event.currentTarget) setCommandOpen(false); }}>
          <div className="ops-command" role="dialog" aria-modal="true" aria-label="命令面板">
            <label className="ops-command-input"><Icon name="search" size={16} /><input ref={commandInput} value={commandQuery} onChange={event => { setCommandQuery(event.target.value); setCommandIndex(0); }} onKeyDown={onCommandKeyDown} placeholder="搜索页面或执行命令…" /><kbd>ESC</kbd></label>
            <div className="ops-command-results">
              <span className="ops-command-label">{commandQuery ? '搜索结果' : '快速访问'}</span>
              {commandItems.length === 0 ? <div className="ops-command-empty">没有匹配的命令</div> : commandItems.map((item, index) => (
                <button type="button" key={item.id} className={index === commandIndex ? 'active' : ''} onMouseEnter={() => setCommandIndex(index)} onClick={() => { item.run(); setCommandOpen(false); }}>
                  <span className="ops-command-icon"><Icon name={item.icon} size={15} /></span>
                  <span><strong>{item.label}</strong><small>{item.hint}</small></span>
                  {index === commandIndex && <kbd>↵</kbd>}
                </button>
              ))}
            </div>
            <footer><span><kbd>↑</kbd><kbd>↓</kbd> 导航</span><span><kbd>↵</kbd> 打开</span><span><kbd>ESC</kbd> 关闭</span></footer>
          </div>
        </div>
      )}
    </div>
  );
}
