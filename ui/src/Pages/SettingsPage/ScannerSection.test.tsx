import { MockedProvider, MockedResponse } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { GraphQLError } from 'graphql'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import ScannerSection, {
  SCANNER_STATUS_QUERY,
  SCAN_MUTATION,
} from './ScannerSection'
import { ScannerStatusProvider } from '../../components/scanner/ScannerStatus'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string,
      options?: Record<string, string | number>
    ) => {
      let text = fallback ?? key
      if (options) {
        for (const [optionKey, optionValue] of Object.entries(options)) {
          text = text.split(`{{${optionKey}}}`).join(String(optionValue))
        }
      }
      return text
    },
    i18n: { language: 'en' },
  }),
}))

vi.mock('./PeriodicScanner', () => ({
  default: () => null,
}))

vi.mock('./ScannerConcurrentWorkers', () => ({
  ScannerConcurrentWorkers: () => null,
}))

type ScannerStatusMock = {
  active: boolean
  inProgress: number
  waiting: number
  completed: number
  total: number
  filePhase?: string
  filesCompleted?: number
  filesTotal?: number
}

const scannerStatusMock = (overrides: ScannerStatusMock) => {
  const scannerStatus = {
    filePhase: '',
    filesCompleted: 0,
    filesTotal: 0,
    ...overrides,
  }
  return {
    request: { query: SCANNER_STATUS_QUERY },
    result: { data: { scannerStatus } },
    newData: () => ({ data: { scannerStatus } }),
  }
}

const renderSection = (mocks: MockedResponse[]) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <ScannerStatusProvider enabled>
        <ScannerSection />
      </ScannerStatusProvider>
    </MockedProvider>
  )

describe('ScannerSection', () => {
  test('restores active scanning state and progress after refresh', async () => {
    renderSection([
      scannerStatusMock({
        active: true,
        inProgress: 2,
        waiting: 34,
        completed: 12,
        total: 48,
      }),
    ])

    expect(await screen.findByText('Scanning in progress')).toBeInTheDocument()
    expect(screen.getByText('12 of 48 albums')).toBeInTheDocument()
    expect(screen.getByText('2 running · 34 queued')).toBeInTheDocument()
    const progress = screen.getByRole('progressbar', {
      name: 'Scanning progress',
    })
    expect(progress).toHaveAttribute('aria-valuenow', '12')
    expect(progress).toHaveAttribute('aria-valuemax', '48')
    const fill = progress.firstElementChild
    expect(fill?.querySelector('.scanner-progress-shine')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Scanning…' })).toBeDisabled()
  })

  test('shows checking file progress with album context', async () => {
    renderSection([
      scannerStatusMock({
        active: true,
        inProgress: 1,
        waiting: 4,
        completed: 2,
        total: 7,
        filePhase: 'checking',
        filesCompleted: 42,
        filesTotal: 141,
      }),
    ])

    expect(await screen.findByText('Checking files')).toBeInTheDocument()
    expect(screen.getByText('42 of 141 files')).toBeInTheDocument()
    expect(screen.getByText('Album progress')).toBeInTheDocument()
    expect(screen.getByText('2 of 7 albums')).toBeInTheDocument()
    expect(
      screen.getByText('Album 3 of 7 · 1 running · 4 queued')
    ).toBeInTheDocument()
    const fileProgress = screen.getByRole('progressbar', {
      name: 'File progress',
    })
    expect(fileProgress).toHaveAttribute('aria-valuenow', '42')
    expect(fileProgress).toHaveAttribute('aria-valuemax', '141')
    const albumProgress = screen.getByRole('progressbar', {
      name: 'Scanning progress',
    })
    expect(albumProgress).toHaveAttribute('aria-valuenow', '2')
    expect(albumProgress).toHaveAttribute('aria-valuemax', '7')
  })

  test('shows processing file progress', async () => {
    renderSection([
      scannerStatusMock({
        active: true,
        inProgress: 1,
        waiting: 3,
        completed: 3,
        total: 7,
        filePhase: 'processing',
        filesCompleted: 96,
        filesTotal: 141,
      }),
    ])

    expect(await screen.findByText('Processing files')).toBeInTheDocument()
    expect(screen.getByText('96 of 141 files')).toBeInTheDocument()
    expect(screen.getByText('Album progress')).toBeInTheDocument()
    expect(screen.getByText('3 of 7 albums')).toBeInTheDocument()
    expect(
      screen.getByText('Album 4 of 7 · 1 running · 3 queued')
    ).toBeInTheDocument()
    const fileProgress = screen.getByRole('progressbar', {
      name: 'File progress',
    })
    expect(fileProgress).toHaveAttribute('aria-valuenow', '96')
    expect(fileProgress).toHaveAttribute('aria-valuemax', '141')
    const albumProgress = screen.getByRole('progressbar', {
      name: 'Scanning progress',
    })
    expect(albumProgress).toHaveAttribute('aria-valuenow', '3')
    expect(albumProgress).toHaveAttribute('aria-valuemax', '7')
  })

  test('falls back to album progress when file progress is unavailable', async () => {
    renderSection([
      scannerStatusMock({
        active: true,
        inProgress: 1,
        waiting: 4,
        completed: 0,
        total: 5,
        filePhase: 'checking',
        filesCompleted: 0,
        filesTotal: 0,
      }),
    ])

    expect(await screen.findByText('Scanning in progress')).toBeInTheDocument()
    expect(screen.getByText('0 of 5 albums')).toBeInTheDocument()
    expect(screen.getByText('1 running · 4 queued')).toBeInTheDocument()
    const progress = screen.getByRole('progressbar', {
      name: 'Scanning progress',
    })
    expect(progress).toHaveAttribute('aria-valuenow', '0')
    expect(progress).toHaveAttribute('aria-valuemax', '5')
    expect(
      screen.queryByRole('progressbar', { name: 'File progress' })
    ).not.toBeInTheDocument()
  })

  test('falls back to album progress for an unknown file phase', async () => {
    renderSection([
      scannerStatusMock({
        active: true,
        inProgress: 1,
        waiting: 0,
        completed: 0,
        total: 1,
        filePhase: 'preparing',
        filesCompleted: 10,
        filesTotal: 20,
      }),
    ])

    expect(await screen.findByText('Scanning in progress')).toBeInTheDocument()
    expect(screen.getByText('0 of 1 albums')).toBeInTheDocument()
    expect(screen.queryByText('10 of 20 files')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('progressbar', { name: 'File progress' })
    ).not.toBeInTheDocument()
  })

  test('shows completed state and re-enables scan button', async () => {
    renderSection([
      scannerStatusMock({
        active: false,
        inProgress: 0,
        waiting: 0,
        completed: 48,
        total: 48,
        filePhase: 'processing',
        filesCompleted: 141,
        filesTotal: 141,
      }),
    ])

    expect(await screen.findByText('Scanning complete')).toBeInTheDocument()
    expect(screen.getByText('48 of 48 albums')).toBeInTheDocument()
    expect(
      screen.getByText('All queued albums have been processed')
    ).toBeInTheDocument()
    const progress = screen.getByRole('progressbar', {
      name: 'Scanning progress',
    })
    expect(progress).toHaveAttribute('aria-valuenow', '48')
    expect(
      progress.querySelector('.scanner-progress-shine')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('progressbar', { name: 'File progress' })
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Scan all users' })).toBeEnabled()
  })

  test('hides progress card when idle', async () => {
    renderSection([
      scannerStatusMock({
        active: false,
        inProgress: 0,
        waiting: 0,
        completed: 0,
        total: 0,
      }),
    ])

    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Scan all users' })
      ).toBeEnabled()
    )
    expect(
      screen.queryByRole('progressbar', { name: 'Scanning progress' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('progressbar', { name: 'File progress' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Scanning complete')).not.toBeInTheDocument()
    expect(
      screen.queryByText('Options apply immediately after changing')
    ).not.toBeInTheDocument()
  })

  test('shows the counting phase before scanning becomes active', async () => {
    renderSection([
      scannerStatusMock({
        active: false,
        inProgress: 0,
        waiting: 0,
        completed: 48,
        total: 48,
      }),
      {
        request: { query: SCAN_MUTATION },
        result: {
          data: { scanAll: { success: true, message: 'Scanner started' } },
        },
      },
    ])

    const button = await screen.findByRole('button', {
      name: 'Scan all users',
    })
    await waitFor(() => expect(button).toBeEnabled())
    fireEvent.click(button)

    expect(await screen.findByText('Counting media files')).toBeInTheDocument()
    expect(screen.queryByText('Scanning in progress')).not.toBeInTheDocument()
    expect(screen.queryByText('48 of 48 albums')).not.toBeInTheDocument()
    const countingBar = screen.getByRole('progressbar', {
      name: 'Counting media files',
    })
    expect(countingBar).not.toHaveAttribute('aria-valuenow')
    expect(screen.getByRole('button', { name: 'Scanning…' })).toBeDisabled()
  })

  test('starts scan, refreshes status and disables the button', async () => {
    renderSection([
      scannerStatusMock({
        active: false,
        inProgress: 0,
        waiting: 0,
        completed: 0,
        total: 0,
      }),
      scannerStatusMock({
        active: true,
        inProgress: 1,
        waiting: 4,
        completed: 0,
        total: 5,
      }),
      {
        request: { query: SCAN_MUTATION },
        result: {
          data: { scanAll: { success: true, message: 'Scanner started' } },
        },
      },
    ])

    const button = await screen.findByRole('button', {
      name: 'Scan all users',
    })
    await waitFor(() => expect(button).toBeEnabled())
    fireEvent.click(button)

    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Scanning…' })).toBeDisabled()
    )
    expect(await screen.findByText('Scanning in progress')).toBeInTheDocument()
    expect(screen.getByText('0 of 5 albums')).toBeInTheDocument()
  })

  test('shows load error without blocking the scan action', async () => {
    renderSection([
      {
        request: { query: SCANNER_STATUS_QUERY },
        result: { errors: [new GraphQLError('forbidden')] },
      },
    ])

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not load scanner status'
    )
    expect(screen.getByRole('button', { name: 'Scan all users' })).toBeEnabled()
  })
})
