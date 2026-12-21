import { MockedProvider, MockedResponse } from '@apollo/client/testing'
import { render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import ScannerLoader from './ScannerLoader'
import {
  SCANNER_STATUS_QUERY,
  ScannerStatusProvider,
  useScannerStatus,
} from './ScannerStatus'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
  }),
}))

type Status = {
  active: boolean
  inProgress: number
  waiting: number
  completed: number
  total: number
}

const statusMock = (scannerStatus: Status) => ({
  request: { query: SCANNER_STATUS_QUERY },
  result: { data: { scannerStatus } },
  newData: () => ({ data: { scannerStatus } }),
})

const StatusProbe = () => {
  const { status } = useScannerStatus()
  return <span data-testid="status-probe">{status ? 'loaded' : 'pending'}</span>
}

const renderLoader = (mocks: MockedResponse[]) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <ScannerStatusProvider enabled>
        <ScannerLoader />
        <StatusProbe />
      </ScannerStatusProvider>
    </MockedProvider>
  )

describe('ScannerLoader', () => {
  test('shows a 32px nine-tile loader while scanning is active', async () => {
    renderLoader([
      statusMock({
        active: true,
        inProgress: 1,
        waiting: 4,
        completed: 2,
        total: 7,
      }),
    ])

    const loader = await screen.findByTestId('scanner-loader')
    expect(loader).toHaveAttribute('role', 'status')
    expect(loader).toHaveAccessibleName('Scanning in progress')
    expect(loader).toHaveStyle({
      position: 'fixed',
      width: '32px',
      height: '32px',
      zIndex: '30',
      pointerEvents: 'none',
    })
    expect(loader.children).toHaveLength(9)
    expect(loader.children[6]).toHaveStyle({ backgroundColor: '#22d3ee' })
    expect(loader.children[2]).toHaveStyle({ backgroundColor: '#8b5cf6' })
  })

  test('hides when scanning is not active', async () => {
    renderLoader([
      statusMock({
        active: false,
        inProgress: 0,
        waiting: 0,
        completed: 7,
        total: 7,
      }),
    ])

    await waitFor(() =>
      expect(screen.getByTestId('status-probe')).toHaveTextContent('loaded')
    )
    expect(screen.queryByTestId('scanner-loader')).not.toBeInTheDocument()
  })

  test('does not query or show when disabled', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          statusMock({
            active: true,
            inProgress: 1,
            waiting: 0,
            completed: 0,
            total: 1,
          }),
        ]}
      >
        <ScannerStatusProvider enabled={false}>
          <ScannerLoader />
          <StatusProbe />
        </ScannerStatusProvider>
      </MockedProvider>
    )

    await new Promise(resolve => setTimeout(resolve, 50))
    expect(screen.getByTestId('status-probe')).toHaveTextContent('pending')
    expect(screen.queryByTestId('scanner-loader')).not.toBeInTheDocument()
  })
})
