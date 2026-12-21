import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { beforeEach, describe, expect, test, vi } from 'vitest'
import SearchBar, { SEARCH_QUERY } from './Searchbar'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
  }),
}))

const LocationDisplay = () => {
  const location = useLocation()
  return (
    <div data-testid="location">
      {location.pathname}
      {location.search}
    </div>
  )
}

const searchResultMock = (query: string, albumId?: number) => ({
  request: {
    query: SEARCH_QUERY,
    variables: albumId === undefined ? { query } : { query, albumId },
  },
  result: {
    data: {
      search: {
        query,
        albums: [
          {
            id: 'album-1',
            title: `Album for ${query}`,
            thumbnail: {
              thumbnail: {
                url: '/thumb/album.jpg',
              },
            },
          },
        ],
        media: [
          {
            id: 'media-1',
            title: `${query}.jpg`,
            thumbnail: {
              url: '/thumb/media.jpg',
            },
            album: {
              id: 'album-1',
            },
          },
        ],
      },
    },
  },
})

const renderSearchBar = (
  mocks: ReturnType<typeof searchResultMock>[] = [],
  initialEntry = '/'
) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <SearchBar />
        <LocationDisplay />
      </MemoryRouter>
    </MockedProvider>
  )

beforeEach(() => {
  HTMLElement.prototype.scrollIntoView = vi.fn()
})

describe('SearchBar', () => {
  test('renders the search input with a 1px active border matching the toast border', () => {
    renderSearchBar()

    const input = screen.getByPlaceholderText('Search')
    expect(input).toHaveAttribute('type', 'search')
    expect(input).toHaveClass(
      'block',
      'w-full',
      'rounded-lg',
      'border',
      'bg-white',
      'border-gray-300',
      'text-gray-900',
      'placeholder-gray-400',
      'focus:border-blue-400',
      'dark:focus:border-blue-400',
      'dark:bg-dark-input-bg',
      'dark:border-dark-input-border',
      'dark:text-dark-input-text',
      'dark:placeholder-gray-500',
      'relative',
      'z-10'
    )
    expect(input).not.toHaveClass('focus:ring-1')
    expect(input).not.toHaveClass('focus:ring-2')
    expect(input).not.toHaveClass('focus:ring-blue-400')
    expect(input).not.toHaveClass('focus:ring-opacity-50')
  })

  test('Enter without a selected result opens the search results page', async () => {
    renderSearchBar([searchResultMock('cat')])

    const input = screen.getByPlaceholderText('Search')
    fireEvent.change(input, { target: { value: '  cat  ' } })

    await waitFor(() =>
      expect(
        screen.getByRole('option', { name: /Album for cat/ })
      ).toBeInTheDocument()
    )

    fireEvent.keyDown(input, { key: 'Enter', code: 'Enter' })

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent('/search?q=cat')
    )
  })

  test('Enter with a selected result opens that result album', async () => {
    renderSearchBar([searchResultMock('cat')])

    const input = screen.getByPlaceholderText('Search')
    fireEvent.change(input, { target: { value: 'cat' } })

    await waitFor(() =>
      expect(
        screen.getByRole('option', { name: /Album for cat/ })
      ).toBeInTheDocument()
    )

    fireEvent.keyDown(document, { key: 'ArrowDown' })
    fireEvent.keyDown(input, { key: 'Enter', code: 'Enter' })

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent('/album/album-1')
    )
  })

  test('scopes search to the opened album and keeps the scope in results URL', async () => {
    renderSearchBar([searchResultMock('cat', 7)], '/album/7')

    const input = screen.getByPlaceholderText('Search')
    fireEvent.change(input, { target: { value: 'cat' } })

    await waitFor(() =>
      expect(
        screen.getByRole('option', { name: /Album for cat/ })
      ).toBeInTheDocument()
    )

    fireEvent.keyDown(input, { key: 'Enter', code: 'Enter' })

    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent(
        '/search?q=cat&albumId=7'
      )
    )
  })
})
