import type { Session } from '../auth/AuthContext';

interface TopbarProps {
  session: Session;
  onLogout: () => void;
}

export default function Topbar({ session, onLogout }: TopbarProps) {
  return (
    <header className="topbar">
      <div className="brand">
        <span className="brand-mark">TG</span>
        <span>Token Gateway Console</span>
      </div>
      <div className="topbar-actions">
        <input className="global-search" placeholder="搜索 request_id / Key" />
        <button type="button" className="icon-button">提醒</button>
        <span className="avatar">{session.user.display_name.slice(0, 2)}</span>
        <button type="button" onClick={onLogout}>退出</button>
      </div>
    </header>
  );
}
