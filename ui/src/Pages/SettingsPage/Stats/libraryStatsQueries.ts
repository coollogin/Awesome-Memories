import gql from 'graphql-tag'

export const LIBRARY_STATS_QUERY = gql`
  query libraryStatsQuery {
    libraryStats {
      photos
      videos
      albums
      users
    }
  }
`

export type LibraryStatsQueryData = {
  libraryStats: {
    photos: number
    videos: number
    albums: number
    users: number
  }
}

export const LIBRARY_CATALOG_ESTIMATE_QUERY = gql`
  query libraryCatalogEstimateQuery {
    libraryCatalogEstimate
  }
`

export type LibraryCatalogEstimateQueryData = {
  libraryCatalogEstimate: number
}
