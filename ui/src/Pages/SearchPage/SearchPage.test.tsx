import { ApolloQueryResult } from '@apollo/client'
import { MockedProvider } from '@apollo/client/testing'
import { act, render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, expect, test, vi } from 'vitest'
import useScrollPagination from '../../hooks/useScrollPagination'
import SearchPage, {
  SEARCH_ALBUMS_QUERY,
  SEARCH_MEDIA_QUERY,
} from './SearchPage'

vi.mock('../../components/layout/Layout', () => ({
  default: ({
    children,
    title,
  }: {
    children: React.ReactNode
    title: string
  }) => (
    <div data-testid="Layout">
      <div data-testid="layout-title">{title}</div>
      {children}
    </div>
  ),
}))

vi.mock('../../hooks/useScrollPagination', () => ({
  default: vi.fn(),
}))

vi.mock('../../components/photoGallery/photoGalleryMutations', () => ({
  useMarkFavoriteMutation: () => [vi.fn()],
}))

vi.mock('../../components/photoGallery/ProtectedMedia', () => ({
  ProtectedImage: React.forwardRef<HTMLImageElement, { src?: string }>(
    ({ src }, ref) => <img ref={ref} src={src} alt="" />
  ),
  ProtectedVideo: () => <div />,
}))

const useScrollPaginationMock = vi.mocked(useScrollPagination)

const album = (id: string, title: string) => ({
  __typename: 'Album',
  id,
  title,
  thumbnail: {
    __typename: 'Media',
    id: `thumb-${id}`,
    thumbnail: { __typename: 'MediaURL', url: `/thumb/${id}.jpg` },
  },
})

const media = (id: string) => ({
  __typename: 'Media',
  id,
  type: 'Photo',
  blurhash: null,
  thumbnail: {
    __typename: 'MediaURL',
    url: `/thumb/${id}.jpg`,
    width: 200,
    height: 200,
  },
  highRes: { __typename: 'MediaURL', url: `/high/${id}.jpg` },
  videoWeb: null,
  favorite: false,
})

const albumsMock = (
  query: string,
  offset: number,
  albums: unknown[],
  albumId?: number
) => ({
  request: {
    query: SEARCH_ALBUMS_QUERY,
    variables:
      albumId === undefined
        ? { query, limit: 200, offset }
        : { query, limit: 200, offset, albumId },
  },
  result: {
    data: {
      search: {
        __typename: 'SearchResult',
        query,
        albums,
      },
    },
  },
})

const mediaMock = (
  query: string,
  offset: number,
  mediaItems: unknown[],
  albumId?: number
) => ({
  request: {
    query: SEARCH_MEDIA_QUERY,
    variables:
      albumId === undefined
        ? { query, limit: 200, offset }
        : { query, limit: 200, offset, albumId },
  },
  result: {
    data: {
      search: {
        __typename: 'SearchResult',
        query,
        media: mediaItems,
      },
    },
  },
})

const renderPage = (initialEntry: string, mocks: unknown[]) =>
  render(
    <MockedProvider addTypename={true} mocks={mocks as never}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <SearchPage />
      </MemoryRouter>
    </MockedProvider>
  )

beforeEach(() => {
  useScrollPaginationMock.mockReset()
  useScrollPaginationMock.mockImplementation(() => ({
    containerElem: vi.fn(),
    finished: true,
  }))
})

test('shows matching albums before media', async () => {
  renderPage('/search?q=cat', [
    albumsMock('cat', 0, [album('album-1', 'Cats album')]),
    mediaMock('cat', 0, [media('media-1')]),
  ])

  expect(screen.getByTestId('layout-title')).toHaveTextContent('Search results')
  expect(await screen.findByText('Cats album')).toBeInTheDocument()
  expect(await screen.findByTestId('photo-gallery-wrapper')).toBeInTheDocument()

  const albumsHeading = screen.getByText('Albums')
  const mediaHeading = screen.getByText('Media')
  expect(
    albumsHeading.compareDocumentPosition(mediaHeading) &
      Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy()
  expect(screen.getByRole('link', { name: /Cats album/ })).toHaveAttribute(
    'href',
    '/album/album-1'
  )
  await waitFor(() =>
    expect(
      screen.getByTestId('photo-gallery-wrapper').querySelectorAll('img')
    ).toHaveLength(1)
  )
})

test('loads additional album and media pages', async () => {
  renderPage('/search?q=cat', [
    albumsMock('cat', 0, [album('album-1', 'First album')]),
    albumsMock('cat', 1, [album('album-2', 'Second album')]),
    albumsMock('cat', 2, []),
    mediaMock('cat', 0, [media('media-1')]),
    mediaMock('cat', 1, [media('media-2')]),
  ])

  expect(await screen.findByText('First album')).toBeInTheDocument()
  await screen.findByTestId('photo-gallery-wrapper')
  await waitFor(() =>
    expect(
      screen.getByTestId('photo-gallery-wrapper').querySelectorAll('img')
    ).toHaveLength(1)
  )

  const latestCalls = () => useScrollPaginationMock.mock.calls
  let calls = latestCalls()
  const albumsPagination = calls[calls.length - 2][0]

  await act(async () => {
    await albumsPagination.fetchMore({ variables: { offset: 1 } })
  })
  expect(await screen.findByText('Second album')).toBeInTheDocument()
  expect(screen.getByText('First album')).toBeInTheDocument()

  let emptyPageResult: ApolloQueryResult<unknown> | undefined
  await act(async () => {
    emptyPageResult = await albumsPagination.fetchMore({
      variables: { offset: 2 },
    })
  })
  expect(
    (emptyPageResult?.data as { search?: { albums?: unknown[] } } | undefined)
      ?.search?.albums
  ).toEqual([])
  expect(screen.getByText('First album')).toBeInTheDocument()
  expect(screen.getByText('Second album')).toBeInTheDocument()

  calls = latestCalls()
  const latestMediaPagination = calls[calls.length - 1][0]
  await act(async () => {
    await latestMediaPagination.fetchMore({ variables: { offset: 1 } })
  })

  await waitFor(() =>
    expect(
      screen.getByTestId('photo-gallery-wrapper').querySelectorAll('img')
    ).toHaveLength(2)
  )
  expect(
    Array.from(
      screen.getByTestId('photo-gallery-wrapper').querySelectorAll('img')
    ).map(img => img.getAttribute('src'))
  ).toEqual(['/thumb/media-1.jpg', '/thumb/media-2.jpg'])
})

test('shows an empty-query prompt without querying when q is missing', () => {
  renderPage('/search', [])

  expect(screen.getByText('Enter a search query')).toBeInTheDocument()
})

test('shows a no-results message when nothing matches', async () => {
  renderPage('/search?q=missing', [
    albumsMock('missing', 0, []),
    mediaMock('missing', 0, []),
  ])

  expect(await screen.findByText('No results found')).toBeInTheDocument()
})

test('keeps album scope for results, pagination and offers a global search link', async () => {
  renderPage('/search?q=cat&albumId=7', [
    albumsMock('cat', 0, [album('album-1', 'Scoped album')], 7),
    albumsMock('cat', 1, [album('album-2', 'Second scoped album')], 7),
    mediaMock('cat', 0, [media('media-1')], 7),
    mediaMock('cat', 1, [media('media-2')], 7),
  ])

  expect(
    await screen.findByText('Searching in this album and its subalbums')
  ).toBeInTheDocument()
  expect(
    screen.getByRole('link', { name: 'Search everywhere' })
  ).toHaveAttribute('href', '/search?q=cat')
  expect(await screen.findByText('Scoped album')).toBeInTheDocument()
  await screen.findByTestId('photo-gallery-wrapper')

  const calls = useScrollPaginationMock.mock.calls
  const albumsPagination = calls[calls.length - 2][0]
  const mediaPagination = calls[calls.length - 1][0]

  await act(async () => {
    await albumsPagination.fetchMore({ variables: { offset: 1 } })
  })
  expect(await screen.findByText('Second scoped album')).toBeInTheDocument()

  await act(async () => {
    await mediaPagination.fetchMore({ variables: { offset: 1 } })
  })
  await waitFor(() =>
    expect(
      Array.from(
        screen.getByTestId('photo-gallery-wrapper').querySelectorAll('img')
      ).map(img => img.getAttribute('src'))
    ).toEqual(['/thumb/media-1.jpg', '/thumb/media-2.jpg'])
  )
})

test('treats a malformed albumId query parameter as a global search', async () => {
  renderPage('/search?q=cat&albumId=not-a-number', [
    albumsMock('cat', 0, [album('album-1', 'Global album')]),
    mediaMock('cat', 0, [media('media-1')]),
  ])

  expect(await screen.findByText('Global album')).toBeInTheDocument()
  expect(
    screen.queryByText('Searching in this album and its subalbums')
  ).not.toBeInTheDocument()
})
