import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CatalogPageHeader from './CatalogPageHeader';
import type { SkillViewMode } from './SkillList';

vi.mock('@/features/Connectors', () => ({ CustomConnectorModal: () => null }));
vi.mock('@/features/SkillStore/SkillImportModal', () => ({ openSkillImportModal: vi.fn() }));
vi.mock('@/hooks/useConnectorManagePolicy', () => ({
  useConnectorManageable: () => ({ canManage: true, isPending: false }),
}));

const LocationProbe = () => {
  const location = useLocation();
  return <output data-testid={'location'}>{location.pathname + location.search}</output>;
};

const renderHeader = (viewMode: SkillViewMode) =>
  render(
    <MemoryRouter initialEntries={['/marketplace/skill/installed']}>
      <CatalogPageHeader
        keyword={''}
        refreshing={false}
        viewMode={viewMode}
        onKeywordChange={vi.fn()}
        onRefresh={vi.fn()}
      />
      <LocationProbe />
    </MemoryRouter>,
  );

afterEach(cleanup);

describe('CatalogPageHeader', () => {
  it('shows a Git sync entry on the skills page that opens /marketplace/skill?gitSync=', () => {
    renderHeader('skill');

    const entry = screen.getByRole('button', { name: 'market.skills.gitSync.entry' });
    expect(entry).toBeTruthy();

    fireEvent.click(entry);
    expect(screen.getByTestId('location').textContent).toBe('/marketplace/skill?gitSync=');
  });

  it('renders no Git sync entry on the MCP and connector pages', () => {
    renderHeader('mcp');
    expect(screen.queryByRole('button', { name: 'market.skills.gitSync.entry' })).toBeNull();

    cleanup();
    renderHeader('connector');
    expect(screen.queryByRole('button', { name: 'market.skills.gitSync.entry' })).toBeNull();
  });
});
