import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import App from '../App';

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
    expect(screen.getByText('登录内部运营控制台')).toBeTruthy();
  });
});
