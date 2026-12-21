import React from 'react'
import { MockedProvider } from '@apollo/client/testing'
import { render, screen } from '@testing-library/react'
import { GraphQLError } from 'graphql'
import { describe, expect, test } from 'vitest'
import StatsSection from './StatsSection'
import {
  LIBRARY_CATALOG_ESTIMATE_QUERY,
  LIBRARY_STATS_QUERY,
} from './libraryStatsQueries'
import { ScannerStatusProvider } from '../../../components/scanner/ScannerStatus'

const renderSection = (
  mocks: React.ComponentProps<typeof MockedProvider>['mocks']
) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <ScannerStatusProvider enabled={false}>
        <StatsSection />
      </ScannerStatusProvider>
    </MockedProvider>
  )

const statsMock = (libraryStats: {
  photos: number
  videos: number
  albums: number
  users: number
}) => ({
  request: { query: LIBRARY_STATS_QUERY },
  result: { data: { libraryStats } },
  newData: () => ({ data: { libraryStats } }),
})

const estimateMock = (libraryCatalogEstimate: number) => ({
  request: { query: LIBRARY_CATALOG_ESTIMATE_QUERY },
  result: { data: { libraryCatalogEstimate } },
  newData: () => ({ data: { libraryCatalogEstimate } }),
})

describe('StatsSection', () => {
  test('renders library counts and the catalog estimate', async () => {
    renderSection([
      statsMock({ photos: 12847, videos: 321, albums: 32, users: 4 }),
      estimateMock(13168),
    ])

    expect(await screen.findByText('12,847')).toBeInTheDocument()
    expect(screen.getByText('321')).toBeInTheDocument()
    expect(screen.getByText('32')).toBeInTheDocument()
    expect(screen.getByText('4')).toBeInTheDocument()
    expect(screen.getByText('Photos')).toBeInTheDocument()
    expect(screen.getByText('Videos')).toBeInTheDocument()
    expect(screen.getByText('Albums')).toBeInTheDocument()
    expect(screen.getByText('Users')).toBeInTheDocument()
    expect(
      await screen.findByText(
        'Approximate number of media files in the catalog - 13,168'
      )
    ).toBeInTheDocument()
  })

  test('shows a local error without breaking the section', async () => {
    renderSection([
      {
        request: { query: LIBRARY_STATS_QUERY },
        result: { errors: [new GraphQLError('forbidden')] },
      },
      estimateMock(0),
    ])

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not load statistics'
    )
  })

  test('keeps counts visible when the catalog estimate fails', async () => {
    renderSection([
      statsMock({ photos: 7, videos: 2, albums: 1, users: 1 }),
      {
        request: { query: LIBRARY_CATALOG_ESTIMATE_QUERY },
        result: { errors: [new GraphQLError('walk failed')] },
      },
    ])

    expect(await screen.findByText('7')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(
      await screen.findByText(
        'Approximate number of media files in the catalog - —'
      )
    ).toBeInTheDocument()
  })
})
