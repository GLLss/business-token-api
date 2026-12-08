import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import App from '../App';
import AppShell from './AppShell';

describe('App shell', () => {
  it('renders customer login before authentication', () => {
    render(
      <MemoryRouter initialEntries={['/console/overview']}>
        <App />
      </MemoryRouter>
    );
    expect(screen.getByText('登录客户控制台')).toBeTruthy();
  });

  it('renders the hidden operations login on /admin/login', () => {
    render(
      <MemoryRouter initialEntries={['/admin/login']}>
        <App />
      </MemoryRouter>
    );
    expect(screen.getByText('登录运营控制台')).toBeTruthy();
  });

  it('groups customer navigation and exposes the ARC scenario label', () => {
    render(
      <MemoryRouter initialEntries={['/console/overview']}>
        <AppShell
          session={{
            user: { id: 1, email: 'user@example.com', display_name: '测试用户' },
            role: 'admin',
            menus: [
              { title: '用量概览', path: '/console/overview' },
              { title: 'API Key', path: '/console/api-keys' }
            ]
          }}
          onLogout={() => undefined}
        >
          <div>content</div>
        </AppShell>
      </MemoryRouter>
    );

    expect(screen.getByText('客户控制台')).toBeTruthy();
    expect(screen.getByRole('heading', { name: '概览' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: '接入' })).toBeTruthy();
  });
});
