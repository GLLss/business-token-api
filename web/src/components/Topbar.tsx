import type { Session } from '../auth/AuthContext';

interface TopbarProps {
  session: Session;
  onLogout: () => void;
  onMenuClick?: () => void;
  menuOpen?: boolean;
}

export default function Topbar({ session, onLogout, onMenuClick, menuOpen = false }: TopbarProps) {
  return (
    <header className="topbar">
      {onMenuClick && <button type="button" className="topbar-menu-button" onClick={onMenuClick} aria-label={menuOpen ? '关闭导航' : '打开导航'} aria-expanded={menuOpen}>☰</button>}
      <div className="brand">
        <span className="brand-mark">A</span>
        <span>ARC</span>
        <span className="brand-scenario">客户控制台</span>
      </div>
      <div className="topbar-actions">
        <button type="button" className="icon-button">通知</button>
        <div className="topbar-user">
          <span className="avatar">{session.user.display_name.slice(0, 1)}</span>
          <span>{session.user.display_name}</span>
        </div>
        <button type="button" onClick={onLogout}>退出</button>
      </div>
    </header>
  );
}
