import type { ReactNode } from 'react';
import type { Session } from '../auth/AuthContext';
import Sidebar from './Sidebar';
import Topbar from './Topbar';

interface AppShellProps {
  children: ReactNode;
  session: Session;
  onLogout: () => void;
}

export default function AppShell({ children, session, onLogout }: AppShellProps) {
  return (
    <div className="app-shell">
      <Topbar session={session} onLogout={onLogout} />
      <div className="app-body">
        <Sidebar menus={session.menus} />
        <main className="app-main">{children}</main>
      </div>
    </div>
  );
}
