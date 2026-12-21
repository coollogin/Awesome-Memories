import React, {
  useCallback,
  useEffect,
  useMemo,
  useReducer,
  useRef,
} from 'react'
import { ApolloQueryResult, NetworkStatus, gql, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router-dom'
import Layout from '../../components/layout/Layout'
import AlbumBoxes from '../../components/albumGallery/AlbumBoxes'
import MediaGallery, {
  MEDIA_GALLERY_FRAGMENT,
} from '../../components/photoGallery/MediaGallery'
import PaginateLoader from '../../components/PaginateLoader'
import useScrollPagination from '../../hooks/useScrollPagination'
import { parseSearchAlbumId } from '../../helpers/utils'
import {
  mediaGalleryReducer,
  urlPresentModeSetupHook,
} from '../../components/photoGallery/mediaGalleryReducer'
import {
  searchAlbums,
  searchAlbumsVariables,
} from './__generated__/searchAlbums'
import { searchMedia, searchMediaVariables } from './__generated__/searchMedia'

const PAGE_SIZE = 200

export const SEARCH_ALBUMS_QUERY = gql`
  query searchAlbums(
    $query: String!
    $limit: Int
    $offset: Int
    $albumId: Int
  ) {
    search(
      query: $query
      limitMedia: 0
      limitAlbums: $limit
      offsetMedia: 0
      offsetAlbums: $offset
      albumId: $albumId
    ) {
      albums {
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
  }
`

export const SEARCH_MEDIA_QUERY = gql`
  ${MEDIA_GALLERY_FRAGMENT}

  query searchMedia($query: String!, $limit: Int, $offset: Int, $albumId: Int) {
    search(
      query: $query
      limitMedia: $limit
      limitAlbums: 0
      offsetMedia: $offset
      offsetAlbums: 0
      albumId: $albumId
    ) {
      media {
        ...MediaGalleryFields
      }
    }
  }
`

const SearchPage = () => {
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const query = (searchParams.get('q') || '').trim()
  const albumId = parseSearchAlbumId(searchParams.get('albumId'))

  return (
    <Layout title={t('search_page.title', 'Search results')}>
      <h1 className="mb-4 text-xl font-semibold text-gray-900 dark:text-gray-200">
        {t('search_page.title', 'Search results')}
      </h1>
      {albumId !== null && query !== '' && (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-blue-200 bg-blue-50 px-3.5 py-2.5 text-sm text-blue-900 dark:border-blue-500/30 dark:bg-blue-500/10 dark:text-blue-200">
          <span>
            {t(
              'search_page.scoped_hint',
              'Searching in this album and its subalbums'
            )}
          </span>
          <Link
            to={`/search?q=${encodeURIComponent(query)}`}
            className="font-semibold text-blue-700 hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400 dark:text-blue-300"
          >
            {t('search_page.search_everywhere', 'Search everywhere')}
          </Link>
        </div>
      )}
      {query === '' ? (
        <div className="mt-8 text-center text-gray-700 dark:text-gray-300">
          {t('search_page.empty_query', 'Enter a search query')}
        </div>
      ) : (
        <SearchPageResults
          key={`${query}:${albumId ?? ''}`}
          query={query}
          albumId={albumId}
        />
      )}
    </Layout>
  )
}

const SearchPageResults = ({
  query,
  albumId,
}: {
  query: string
  albumId: number | null
}) => {
  const { t } = useTranslation()

  const {
    data: albumsData,
    loading: albumsLoading,
    error: albumsError,
    fetchMore: fetchMoreAlbumsBase,
  } = useQuery<searchAlbums, searchAlbumsVariables>(SEARCH_ALBUMS_QUERY, {
    variables: {
      query,
      limit: PAGE_SIZE,
      offset: 0,
      ...(albumId !== null ? { albumId } : {}),
    },
  })

  const {
    data: mediaData,
    loading: mediaLoading,
    error: mediaError,
    fetchMore: fetchMoreMediaBase,
  } = useQuery<searchMedia, searchMediaVariables>(SEARCH_MEDIA_QUERY, {
    variables: {
      query,
      limit: PAGE_SIZE,
      offset: 0,
      ...(albumId !== null ? { albumId } : {}),
    },
  })

  const albumsExhausted = useRef(false)
  const mediaExhausted = useRef(false)

  const fetchMoreAlbums = useCallback(
    async (args: {
      variables: { offset: number }
    }): Promise<ApolloQueryResult<searchAlbums>> => {
      if (albumsExhausted.current) {
        return {
          data: {
            search: { __typename: 'SearchResult', albums: [] },
          },
          loading: false,
          networkStatus: NetworkStatus.ready,
        }
      }

      let pageCount = 0
      const result = await fetchMoreAlbumsBase({
        variables: {
          query,
          limit: PAGE_SIZE,
          offset: args.variables.offset,
          ...(albumId !== null ? { albumId } : {}),
        },
        updateQuery: (previous, { fetchMoreResult }) => {
          if (!fetchMoreResult) return previous
          const page = fetchMoreResult.search.albums
          pageCount = page.length
          if (page.length === 0) return previous
          return {
            ...previous,
            search: {
              ...previous.search,
              albums: [...previous.search.albums, ...page],
            },
          }
        },
      })

      if (pageCount === 0) {
        albumsExhausted.current = true
        return {
          ...result,
          data: result.data
            ? {
                ...result.data,
                search: {
                  ...result.data.search,
                  albums: [],
                },
              }
            : result.data,
        }
      }
      return result
    },
    [fetchMoreAlbumsBase, query, albumId]
  )

  const fetchMoreMedia = useCallback(
    async (args: {
      variables: { offset: number }
    }): Promise<ApolloQueryResult<searchMedia>> => {
      if (mediaExhausted.current) {
        return {
          data: {
            search: { __typename: 'SearchResult', media: [] },
          },
          loading: false,
          networkStatus: NetworkStatus.ready,
        }
      }

      let pageCount = 0
      const result = await fetchMoreMediaBase({
        variables: {
          query,
          limit: PAGE_SIZE,
          offset: args.variables.offset,
          ...(albumId !== null ? { albumId } : {}),
        },
        updateQuery: (previous, { fetchMoreResult }) => {
          if (!fetchMoreResult) return previous
          const page = fetchMoreResult.search.media
          pageCount = page.length
          if (page.length === 0) return previous
          return {
            ...previous,
            search: {
              ...previous.search,
              media: [...previous.search.media, ...page],
            },
          }
        },
      })

      if (pageCount === 0) {
        mediaExhausted.current = true
        return {
          ...result,
          data: result.data
            ? {
                ...result.data,
                search: {
                  ...result.data.search,
                  media: [],
                },
              }
            : result.data,
        }
      }
      return result
    },
    [fetchMoreMediaBase, query, albumId]
  )

  const { containerElem: albumsContainerElem, finished: albumsFinished } =
    useScrollPagination<searchAlbums>({
      loading: albumsLoading,
      fetchMore: fetchMoreAlbums,
      data: albumsData,
      getItems: data => data.search.albums,
    })

  const { containerElem: mediaContainerElem, finished: mediaFinished } =
    useScrollPagination<searchMedia>({
      loading: mediaLoading,
      fetchMore: fetchMoreMedia,
      data: mediaData,
      getItems: data => data.search.media,
    })

  const albums = albumsData?.search.albums ?? []
  const media = useMemo(() => mediaData?.search.media ?? [], [mediaData])

  const [mediaState, dispatchMedia] = useReducer(mediaGalleryReducer, {
    presenting: false,
    activeIndex: -1,
    media: [],
  })

  useEffect(() => {
    dispatchMedia({ type: 'replaceMedia', media })
  }, [media])

  urlPresentModeSetupHook({
    dispatchMedia,
    openPresentMode: event => {
      dispatchMedia({
        type: 'openPresentMode',
        activeIndex: event.state.activeIndex,
      })
    },
  })

  if (albumsError || mediaError) {
    const error = (albumsError || mediaError)!
    return <div>{error.message}</div>
  }

  const loading = albumsLoading || mediaLoading
  if (loading && albums.length === 0 && media.length === 0) {
    return (
      <div className="mt-8 text-center">
        {t('header.search.loading', 'Loading results...')}
      </div>
    )
  }

  if (!loading && albums.length === 0 && media.length === 0) {
    return (
      <div className="mt-8 text-center">
        {t('header.search.no_results', 'No results found')}
      </div>
    )
  }

  return (
    <div>
      {albums.length > 0 && (
        <section aria-label={t('header.search.result_type.albums', 'Albums')}>
          <h2 className="mb-2 text-sm font-semibold uppercase text-gray-700 dark:text-gray-200">
            {t('header.search.result_type.albums', 'Albums')}
          </h2>
          <div ref={albumsContainerElem}>
            <AlbumBoxes albums={albums} />
          </div>
          <PaginateLoader
            active={!albumsFinished && !albumsLoading}
            text={t('general.loading.paginate.albums', 'Loading more albums')}
          />
        </section>
      )}
      {media.length > 0 && (
        <section aria-label={t('header.search.result_type.media', 'Media')}>
          <h2 className="mb-2 text-sm font-semibold uppercase text-gray-700 dark:text-gray-200">
            {t('header.search.result_type.media', 'Media')}
          </h2>
          <div ref={mediaContainerElem}>
            <MediaGallery
              loading={mediaLoading}
              mediaState={mediaState}
              dispatchMedia={dispatchMedia}
            />
          </div>
          <PaginateLoader
            active={!mediaFinished && !mediaLoading}
            text={t('general.loading.paginate.media', 'Loading more media')}
          />
        </section>
      )}
    </div>
  )
}

export default SearchPage
