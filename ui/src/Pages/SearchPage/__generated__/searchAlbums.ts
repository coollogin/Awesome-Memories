/* tslint:disable */
/* eslint-disable */
// @generated
// This file was automatically generated and should not be edited.

// ====================================================
// GraphQL query operation: searchAlbums
// ====================================================

export interface searchAlbums_search_albums_thumbnail_thumbnail {
  __typename: 'MediaURL'
  /**
   * URL for previewing the image
   */
  url: string
}

export interface searchAlbums_search_albums_thumbnail {
  __typename: 'Media'
  id: string
  /**
   * URL to display the media in a smaller resolution
   */
  thumbnail: searchAlbums_search_albums_thumbnail_thumbnail | null
}

export interface searchAlbums_search_albums {
  __typename: 'Album'
  id: string
  title: string
  /**
   * An image in this album used for previewing this album
   */
  thumbnail: searchAlbums_search_albums_thumbnail | null
}

export interface searchAlbums_search {
  __typename: 'SearchResult'
  /**
   * A list of albums that matched the query
   */
  albums: searchAlbums_search_albums[]
}

export interface searchAlbums {
  /**
   * Perform a search query on the contents of the media library
   */
  search: searchAlbums_search
}

export interface searchAlbumsVariables {
  query: string
  limit?: number | null
  offset?: number | null
  albumId?: number | null
}
