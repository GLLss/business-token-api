import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import App from '../App';

describe('App shell', () => {
  it('renders login before authentication', () => {
    render(
      <MemoryRouter initialEntries={['/console/overview']}>
        <App />
      </MemoryRouter>
    );
    expect(screen.getByText('登录组织控制台')).toBeTruthy();
  });
});
