import { useEffect, useState, type ReactNode } from 'react';
import { useLocation } from 'react-router-dom';
import type { Session } from '../auth/AuthContext';
import Sidebar from './Sidebar';
import Topbar from './Topbar';

interface AppShellProps {
  children: ReactNode;
  session: Session;
  onLogout: () => void;
}

export default function AppShell({ children, session, onLogout }: AppShellProps) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const location = useLocation();

  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (!mobileOpen) return;
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setMobileOpen(false);
    };
    window.addEventListener('keydown', closeOnEscape);
    return () => window.removeEventListener('keydown', closeOnEscape);
  }, [mobileOpen]);

  return (
    <div className={`app-shell${mobileOpen ? ' sidebar-mobile-open' : ''}`}>
      <Topbar session={session} onLogout={onLogout} onMenuClick={() => setMobileOpen(value => !value)} menuOpen={mobileOpen} />
      <div className="app-body">
        {mobileOpen && <button type="button" className="sidebar-scrim" aria-label="关闭导航" onClick={() => setMobileOpen(false)} />}
        <Sidebar menus={session.menus} mobileOpen={mobileOpen} onNavigate={() => setMobileOpen(false)} />
        <main className="app-main">{children}</main>
      </div>
    </div>
  );
}
