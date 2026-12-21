import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import MediaSidebar, {
  MediaSidebarMedia,
  SIDEBAR_MEDIA_QUERY,
} from './MediaSidebar'
import { SIDEBAR_DOWNLOAD_QUERY } from '../SidebarDownloadMedia'
import { MediaType } from '../../../__generated__/globalTypes'
import { MemoryRouter } from 'react-router'

import * as authentication from '../../../helpers/authentication'
import {
  ALBUM_PERMISSIONS,
  EffectiveAlbumPermission,
  MY_ALBUM_PERMISSIONS_QUERY,
} from '../../albumACL/aclQueries'

let mockIsAdmin = true

vi.mock('../../routes/AuthorizedRoute', () => ({
  useIsAdmin: () => mockIsAdmin,
  Authorized: ({ children }: { children: React.ReactNode }) => children,
}))

vi.mock('../../../helpers/authentication.ts')

const authToken = vi.mocked(authentication.authToken)

const permissionsFor = (
  allowedPermissions: string[],
  source = 'direct'
): EffectiveAlbumPermission[] =>
  ALBUM_PERMISSIONS.map(permission => ({
    permission,
    allowed: allowedPermissions.includes(permission),
    source: allowedPermissions.includes(permission) ? source : 'default_deny',
    ruleId: null,
    groupId: null,
    groupName: null,
    ruleAlbumId: null,
    inherited: false,
  }))

const permissionsMock = (allowedPermissions: string[], source = 'direct') => ({
  request: {
    query: MY_ALBUM_PERMISSIONS_QUERY,
    variables: { albumId: '2294' },
  },
  result: {
    data: {
      myAlbumPermissions: permissionsFor(allowedPermissions, source),
    },
  },
})

beforeEach(() => {
  mockIsAdmin = true
})

describe('MediaSidebar', () => {
  const media: MediaSidebarMedia = {
    __typename: 'Media',
    id: '6867',
    title: '122A6069.jpg',
    type: MediaType.Photo,
    thumbnail: {
      __typename: 'MediaURL',
      url: '/photo/thumbnail.jpg',
      width: 1024,
      height: 839,
    },
    highRes: {
      __typename: 'MediaURL',
      url: '/photo/highres.jpg',
      width: 5322,
      height: 4362,
    },
    videoWeb: null,
    album: {
      __typename: 'Album',
      id: '2294',
      title: 'album_name',
    },
  }

  const sidebarMediaMock = {
    request: {
      query: SIDEBAR_MEDIA_QUERY,
      variables: { id: media.id },
    },
    result: {
      data: {
        media: {
          ...media,
          videoMetadata: null,
          exif: null,
          faces: [],
          album: { ...media.album, path: [] },
        },
      },
    },
  }

  const sidebarDownloadMock = {
    request: {
      query: SIDEBAR_DOWNLOAD_QUERY,
      variables: { mediaId: media.id },
    },
    result: {
      data: {
        media: {
          id: media.id,
          downloads: [],
        },
      },
    },
  }

  test('render sample image, unauthorized', () => {
    authToken.mockImplementation(() => null)

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <MemoryRouter>
          <MediaSidebar media={media} />
        </MemoryRouter>
      </MockedProvider>
    )

    expect(screen.getByText('122A6069.jpg')).toBeInTheDocument()
    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      'http://localhost:3000/photo/highres.jpg'
    )

    expect(
      screen.queryByText('Set as album cover photo')
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Sharing options')).not.toBeInTheDocument()
  })

  test('render sample image, authorized', () => {
    authToken.mockImplementation(() => 'token-here')

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <MemoryRouter>
          <MediaSidebar media={media} />
        </MemoryRouter>
      </MockedProvider>
    )

    expect(screen.getByText('122A6069.jpg')).toBeInTheDocument()
    expect(screen.getByRole('img')).toHaveAttribute(
      'src',
      'http://localhost:3000/photo/highres.jpg'
    )

    expect(screen.getByText('Set as album cover photo')).toBeInTheDocument()
    expect(screen.getByText('Album path')).toBeInTheDocument()

    screen.debug()
  })

  test('hides album cover controls from non-admin users', () => {
    authToken.mockImplementation(() => 'token-here')
    mockIsAdmin = false

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <MemoryRouter>
          <MediaSidebar media={media} />
        </MemoryRouter>
      </MockedProvider>
    )

    expect(screen.getByText('122A6069.jpg')).toBeInTheDocument()
    expect(
      screen.queryByText('Set as album cover photo')
    ).not.toBeInTheDocument()
  })

  test('falls back to the thumbnail when the high-res preview fails', async () => {
    authToken.mockImplementation(() => null)

    render(
      <MockedProvider mocks={[]} addTypename={false}>
        <MemoryRouter>
          <MediaSidebar media={media} />
        </MemoryRouter>
      </MockedProvider>
    )

    const image = screen.getByRole('img')
    expect(image).toHaveAttribute(
      'src',
      'http://localhost:3000/photo/highres.jpg'
    )

    fireEvent.error(image)

    await waitFor(() => {
      expect(image).toHaveAttribute(
        'src',
        'http://localhost:3000/photo/thumbnail.jpg'
      )
    })
  })

  test('hides the download section for a read-only viewer', async () => {
    authToken.mockImplementation(() => 'token-here')

    render(
      <MockedProvider
        mocks={[
          sidebarMediaMock,
          sidebarDownloadMock,
          permissionsMock(['read']),
        ]}
        addTypename={false}
      >
        <MemoryRouter>
          <MediaSidebar media={{ ...media, downloads: [] }} />
        </MemoryRouter>
      </MockedProvider>
    )

    await screen.findByText('Metadata')
    expect(screen.queryByText('Download')).not.toBeInTheDocument()
  })

  test('hides the download section for a group-granted read-only viewer', async () => {
    authToken.mockImplementation(() => 'token-here')

    render(
      <MockedProvider
        mocks={[
          sidebarMediaMock,
          sidebarDownloadMock,
          permissionsMock(['read'], 'group'),
        ]}
        addTypename={false}
      >
        <MemoryRouter>
          <MediaSidebar media={{ ...media, downloads: [] }} />
        </MemoryRouter>
      </MockedProvider>
    )

    await screen.findByText('Metadata')
    expect(screen.queryByText('Download')).not.toBeInTheDocument()
  })

  test('shows the download section for a viewer with download permission', async () => {
    authToken.mockImplementation(() => 'token-here')

    render(
      <MockedProvider
        mocks={[
          sidebarMediaMock,
          sidebarDownloadMock,
          permissionsMock(['read', 'download']),
        ]}
        addTypename={false}
      >
        <MemoryRouter>
          <MediaSidebar media={{ ...media, downloads: [] }} />
        </MemoryRouter>
      </MockedProvider>
    )

    expect(await screen.findByText('Download')).toBeInTheDocument()
  })
})
