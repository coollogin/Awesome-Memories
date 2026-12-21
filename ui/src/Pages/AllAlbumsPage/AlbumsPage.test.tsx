import React from 'react'
import { MockedProvider } from '@apollo/client/testing'
import { gql } from '@apollo/client'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import AlbumsPage from './AlbumsPage'
import { OrderDirection } from '../../__generated__/globalTypes'

vi.mock('../../components/layout/Layout', () => ({
  default: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
}))

const GET_MY_ALBUMS = gql`
  query getMyAlbums($orderBy: String, $orderDirection: OrderDirection) {
    myAlbums(
      order: { order_by: $orderBy, order_direction: $orderDirection }
      onlyRoot: true
      showEmpty: true
    ) {
      id
      title
      thumbnail {
        id
        thumbnail {
          url
        }
      }
    }
  }
`

const renderAlbumsPage = (
  mocks: React.ComponentProps<typeof MockedProvider>['mocks']
) =>
  render(
    <MemoryRouter initialEntries={['/albums']}>
      <MockedProvider mocks={mocks} addTypename={false}>
        <AlbumsPage />
      </MockedProvider>
    </MemoryRouter>
  )

beforeEach(() => {
  window.history.replaceState({}, '', '/albums')
})

afterEach(() => {
  window.history.replaceState({}, '', '/')
})

test('defaults album sorting to title ascending', async () => {
  renderAlbumsPage([
    {
      request: {
        query: GET_MY_ALBUMS,
        variables: {
          orderBy: 'title',
          orderDirection: OrderDirection.ASC,
        },
      },
      result: {
        data: {
          myAlbums: [
            {
              id: '1',
              title: 'Family',
              thumbnail: null,
            },
          ],
        },
      },
    },
  ])

  expect(await screen.findByText('Family')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Sort/ }))
  expect(document.querySelector('select')).toHaveValue('title')
})

test('respects an explicit album sorting URL parameter', async () => {
  window.history.replaceState(
    {},
    '',
    '/albums?orderBy=updated_at&orderDirection=DESC'
  )

  renderAlbumsPage([
    {
      request: {
        query: GET_MY_ALBUMS,
        variables: {
          orderBy: 'updated_at',
          orderDirection: OrderDirection.DESC,
        },
      },
      result: {
        data: {
          myAlbums: [
            {
              id: '2',
              title: 'Recent',
              thumbnail: null,
            },
          ],
        },
      },
    },
  ])

  expect(await screen.findByText('Recent')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Sort/ }))
  await waitFor(() =>
    expect(document.querySelector('select')).toHaveValue('updated_at')
  )
})

test('does not show a back button', async () => {
  renderAlbumsPage([
    {
      request: {
        query: GET_MY_ALBUMS,
        variables: {
          orderBy: 'title',
          orderDirection: OrderDirection.ASC,
        },
      },
      result: {
        data: {
          myAlbums: [
            {
              id: '1',
              title: 'Family',
              thumbnail: null,
            },
          ],
        },
      },
    },
  ])

  expect(await screen.findByText('Family')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Back' })).not.toBeInTheDocument()
})
