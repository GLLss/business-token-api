import { NavLink } from 'react-router-dom';
import type { Menu } from '../auth/AuthContext';
import { groupCustomerMenus } from '../navigation';

export default function Sidebar({ menus, mobileOpen = false, onNavigate }: {
  menus: Menu[];
  mobileOpen?: boolean;
  onNavigate?: () => void;
}) {
  const groups = groupCustomerMenus(menus);
  return (
    <aside className={`sidebar${mobileOpen ? ' mobile-open' : ''}`}>
      {groups.map(group => (
        <section className="sidebar-section" key={group.title}>
          <h2>{group.title}</h2>
          {group.items.map(item => (
            <NavLink
              key={item.path}
              to={item.path}
              title={item.description ?? item.title}
              onClick={onNavigate}
              className={({ isActive }) => isActive ? 'active' : ''}
            >
              <span className="nav-glyph" aria-hidden="true">{item.glyph}</span>
              <span>{item.title}</span>
            </NavLink>
          ))}
        </section>
      ))}
    </aside>
  );
}
