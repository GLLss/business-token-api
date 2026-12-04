import { NavLink } from 'react-router-dom';
import type { Menu } from '../auth/AuthContext';

export default function Sidebar({ menus }: { menus: Menu[] }) {
  return (
    <aside className="sidebar">
      <h2>工作台</h2>
      {menus.map(menu => (
        <NavLink key={menu.path} to={menu.path} className={({ isActive }) => isActive ? 'active' : ''}>
          {menu.title}
        </NavLink>
      ))}
    </aside>
  );
}
