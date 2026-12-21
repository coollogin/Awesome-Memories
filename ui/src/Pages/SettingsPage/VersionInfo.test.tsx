import { render, screen } from '@testing-library/react'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import VersionInfo from './VersionInfo'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
    i18n: { language: 'en' },
  }),
}))

describe('VersionInfo', () => {
  test('shows a GitHub repository link instead of the commit tile', () => {
    render(<VersionInfo />)

    expect(screen.getByText('Release Version')).toBeInTheDocument()
    expect(screen.getByText('Build date')).toBeInTheDocument()
    expect(screen.getByText('GitHub')).toBeInTheDocument()

    const repositoryLink = screen.getByRole('link', {
      name: 'Awesome Memories',
    })
    expect(repositoryLink).toHaveAttribute(
      'href',
      'https://github.com/coollogin/Awesome-Memories'
    )
    expect(repositoryLink).toHaveAttribute('target', '_blank')
    expect(repositoryLink).toHaveAttribute('rel', 'noreferrer')

    expect(screen.queryByText('Commit')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /copy commit sha/i })
    ).not.toBeInTheDocument()
  })
})
