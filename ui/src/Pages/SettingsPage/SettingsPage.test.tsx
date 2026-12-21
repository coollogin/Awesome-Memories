import { render, screen } from '@testing-library/react'
import React from 'react'
import { beforeEach, describe, expect, test, vi } from 'vitest'
import SettingsPage from './SettingsPage'

let mockIsAdmin = true

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
    i18n: { language: 'en' },
  }),
}))

vi.mock('react-router-dom', () => ({
  useLocation: () => ({ hash: '' }),
}))

vi.mock('../../components/routes/AuthorizedRoute', () => ({
  useIsAdmin: () => mockIsAdmin,
}))

vi.mock('../../components/layout/Layout', () => ({
  default: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="layout">{children}</div>
  ),
}))

vi.mock('./SettingsSectionNav', () => ({
  default: () => <div data-testid="settings-section-nav" />,
}))

vi.mock('./AppearanceSection', () => ({
  default: () => <div data-testid="appearance-section" />,
}))

vi.mock('./AccountSection', () => ({
  default: () => <div data-testid="account-section" />,
}))

vi.mock('./ScannerSection', () => ({
  default: () => <div data-testid="scanner-section" />,
}))

vi.mock('./Users/UsersTable', () => ({
  default: () => <div data-testid="users-section" />,
}))

vi.mock('./Groups/GroupsTable', () => ({
  default: () => <div data-testid="groups-section" />,
}))

vi.mock('./AlbumAccess/AlbumAccessSection', () => ({
  default: () => <div data-testid="album-access-section" />,
}))

vi.mock('./Stats/StatsSection', () => ({
  default: () => <div data-testid="stats-section" />,
}))

vi.mock('./DatabaseBackup/DatabaseBackupSection', () => ({
  default: () => <div data-testid="database-backup-section" />,
}))

vi.mock('./VersionInfo', () => ({
  default: () => <div data-testid="version-info" />,
}))

beforeEach(() => {
  mockIsAdmin = true
})

describe('SettingsPage', () => {
  test('admin sees library scanner between album access and library statistics', () => {
    mockIsAdmin = true
    render(<SettingsPage />)

    const albumAccess = screen.getByTestId('album-access-section')
    const scanner = screen.getByTestId('scanner-section')
    const stats = screen.getByTestId('stats-section')
    expect(
      albumAccess.compareDocumentPosition(scanner) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(
      scanner.compareDocumentPosition(stats) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  test('admin sees database backup section after stats and before about', () => {
    mockIsAdmin = true
    render(<SettingsPage />)

    const stats = screen.getByTestId('stats-section')
    const backup = screen.getByTestId('database-backup-section')
    const version = screen.getByTestId('version-info')
    expect(
      stats.compareDocumentPosition(backup) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(
      backup.compareDocumentPosition(version) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  test('regular user does not see database backup section', () => {
    mockIsAdmin = false
    render(<SettingsPage />)

    expect(
      screen.queryByTestId('database-backup-section')
    ).not.toBeInTheDocument()
  })
})
