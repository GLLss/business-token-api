import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import DocsPage from './pages/Docs';

describe('DocsPage', () => {
  it('renders quickstart and endpoint catalog', () => {
    render(<DocsPage token="test-token" />);
    expect(screen.getByText('快速开始')).toBeTruthy();
    expect(screen.getByText(/兼容 OpenAI/)).toBeTruthy();
    expect(screen.getByText(/chat\.completions\.create/)).toBeTruthy();
  });
});
