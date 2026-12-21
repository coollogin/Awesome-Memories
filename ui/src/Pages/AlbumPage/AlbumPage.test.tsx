import { MockedProvider, MockedResponse } from '@apollo/client/testing'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import * as authentication from '../../helpers/authentication'
import {
  ALBUM_ACL_GROUPS_QUERY,
  ALBUM_ACL_QUERY,
  ALBUM_ACL_USERS_QUERY,
  ALBUM_PERMISSIONS,
  EffectiveAlbumPermission,
  MY_ALBUM_PERMISSIONS_QUERY,
} from '../../components/albumACL/aclQueries'
import { ALBUM_PATH_QUERY } from '../../components/album/AlbumTitle'
import { ADMIN_QUERY } from '../../components/layout/Layout'
import {
  CURRENT_USER_QUERY,
  FACE_DETECTION_ENABLED_QUERY,
  MAPBOX_QUERY,
} from '../../components/layout/MainMenu'
import { SidebarProvider } from '../../components/sidebar/Sidebar'
import { albumQuery as sidebarAlbumQuery } from '../../components/sidebar/AlbumSidebar'
import { OrderDirection } from '../../__generated__/globalTypes'
import AlbumPage, { ALBUM_QUERY } from './AlbumPage'

vi.mock('../../helpers/authentication.ts')
vi.mock('../../hooks/useScrollPagination', () => ({
  default: () => ({
    containerElem: null,
    finished: true,
  }),
}))

const authTokenMock = vi.mocked(authentication.authToken)
const ALBUM_ID = '1'

const permissionsFromSource = (
  source: string,
  allowed: boolean
): EffectiveAlbumPermission[] =>
  ALBUM_PERMISSIONS.map(permission => ({
    permission,
    allowed,
    source,
    ruleId: null,
    groupId: null,
    groupName: null,
    ruleAlbumId: null,
    inherited: false,
  }))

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

const albumQueryMock = {
  request: {
    query: ALBUM_QUERY,
    variables: {
      id: ALBUM_ID,
      onlyFavorites: false,
      mediaOrderBy: 'date_shot',
      orderDirection: OrderDirection.ASC,
      offset: 0,
      limit: 200,
    },
  },
  result: {
    data: {
      album: {
        __typename: 'Album',
        id: ALBUM_ID,
        title: 'Album one',
        subAlbums: [],
        media: [],
      },
    },
  },
}

const adminQueryMock = (admin: boolean) => ({
  request: { query: ADMIN_QUERY },
  result: { data: { myUser: { admin } } },
})

const layoutMocks = [
  {
    request: { query: MAPBOX_QUERY },
    result: { data: { mapboxToken: null } },
  },
  {
    request: { query: FACE_DETECTION_ENABLED_QUERY },
    result: { data: { siteInfo: { faceDetectionEnabled: false } } },
  },
  {
    request: { query: CURRENT_USER_QUERY },
    result: { data: { myUser: { id: '1', username: 'admin' } } },
  },
  {
    request: { query: ALBUM_PATH_QUERY, variables: { id: ALBUM_ID } },
    result: {
      data: { album: { __typename: 'Album', id: ALBUM_ID, path: [] } },
    },
  },
]

const sidebarAlbumQueryMock = {
  request: {
    query: sidebarAlbumQuery,
    variables: { id: ALBUM_ID },
  },
  result: {
    data: { album: { __typename: 'Album', id: ALBUM_ID, title: 'Album one' } },
  },
}

const sidebarPermissionsQueryMock = {
  request: {
    query: MY_ALBUM_PERMISSIONS_QUERY,
    variables: { albumId: ALBUM_ID },
  },
  result: {
    data: { myAlbumPermissions: permissionsFor(ALBUM_PERMISSIONS) },
  },
}

const permissionsQueryMock = (
  allowedPermissions: string[],
  source = 'direct'
) => ({
  request: {
    query: MY_ALBUM_PERMISSIONS_QUERY,
    variables: { albumId: ALBUM_ID },
  },
  result: {
    data: {
      myAlbumPermissions: permissionsFor(allowedPermissions, source),
    },
  },
})

const aclQueryMock = {
  request: {
    query: ALBUM_ACL_QUERY,
    variables: { albumId: ALBUM_ID },
  },
  result: {
    data: {
      albumACL: [],
      myAlbumPermissions: permissionsFromSource('system_admin', true),
      myUser: { id: '1', admin: true },
    },
  },
}

const aclUsersQueryMock = {
  request: { query: ALBUM_ACL_USERS_QUERY },
  result: { data: { user: [] } },
}

const aclGroupsQueryMock = {
  request: { query: ALBUM_ACL_GROUPS_QUERY },
  result: { data: { groups: [] } },
}

const renderAlbumPage = (mocks: MockedResponse[]) =>
  render(
    <MockedProvider mocks={mocks} addTypename={false}>
      <SidebarProvider>
        <MemoryRouter initialEntries={[`/album/${ALBUM_ID}`]}>
          <Routes>
            <Route path="/album/:id" element={<AlbumPage />} />
            <Route path="/albums" element={<div data-testid="albums-page" />} />
          </Routes>
        </MemoryRouter>
      </SidebarProvider>
    </MockedProvider>
  )

const flushQueries = () =>
  act(async () => {
    await new Promise(resolve => setTimeout(resolve, 10))
  })

beforeEach(() => {
  authTokenMock.mockImplementation(() => 'test-token')
  window.history.replaceState({}, '', '/')
})

afterEach(() => {
  authTokenMock.mockReset()
  window.history.replaceState({}, '', '/')
})

test('AlbumPage renders gallery for a read-only user', async () => {
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read']),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  await flushQueries()
  expect(screen.getByText('Sort')).toBeInTheDocument()
  expect(screen.queryByLabelText('Sort direction')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Manage album access' })
  ).not.toBeInTheDocument()
  expect(screen.queryByTestId('AlbumACLPanel')).not.toBeInTheDocument()
})

test('hides Album options for a read-only viewer', async () => {
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read']),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  await flushQueries()
  expect(
    screen.queryByRole('button', { name: 'Album options' })
  ).not.toBeInTheDocument()
})

test('hides Album options for a group-granted read-only viewer', async () => {
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read'], 'group'),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  await flushQueries()
  expect(
    screen.queryByRole('button', { name: 'Album options' })
  ).not.toBeInTheDocument()
})

test('shows Album options for a viewer with download permission', async () => {
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read', 'download']),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  expect(
    await screen.findByRole('button', { name: 'Album options' })
  ).toBeInTheDocument()
})

test('non-admin cannot open the album ACL panel from the URL', async () => {
  window.history.replaceState({}, '', `/album/${ALBUM_ID}?panel=acl`)
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read']),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  await flushQueries()
  expect(screen.getByText('Sort')).toBeInTheDocument()
  expect(screen.queryByTestId('AlbumACLPanel')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Manage album access' })
  ).not.toBeInTheDocument()
})

test('admin opens the album ACL panel from album options and returns to gallery', async () => {
  renderAlbumPage([
    adminQueryMock(true),
    adminQueryMock(true),
    albumQueryMock,
    ...layoutMocks,
    layoutMocks[3],
    sidebarAlbumQueryMock,
    sidebarPermissionsQueryMock,
    aclQueryMock,
    aclUsersQueryMock,
    aclGroupsQueryMock,
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()
  fireEvent.click(await screen.findByRole('button', { name: 'Album options' }))

  const manageButton = await screen.findByRole('button', {
    name: 'Manage album access',
  })
  expect(screen.getByText('Album access')).toBeInTheDocument()
  fireEvent.click(manageButton)

  expect(await screen.findByTestId('AlbumACLPanel')).toBeInTheDocument()
  expect(screen.getByText('Direct ACL rules')).toBeInTheDocument()
  expect(
    screen.getByRole('button', { name: 'Back to gallery' })
  ).toBeInTheDocument()
  expect(screen.queryByText('Sort')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Manage album access' })
  ).not.toBeInTheDocument()

  fireEvent.click(screen.getByRole('button', { name: 'Back to gallery' }))

  await waitFor(() =>
    expect(screen.queryByTestId('AlbumACLPanel')).not.toBeInTheDocument()
  )
  expect(screen.getByText('Sort')).toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Manage album access' })
  ).not.toBeInTheDocument()
})

test('shows a back button that returns to the album list', async () => {
  renderAlbumPage([
    adminQueryMock(false),
    albumQueryMock,
    ...layoutMocks,
    permissionsQueryMock(['read']),
  ])

  expect(
    await screen.findByRole('heading', { name: 'Album one' })
  ).toBeInTheDocument()

  fireEvent.click(await screen.findByRole('button', { name: 'Back' }))

  expect(await screen.findByTestId('albums-page')).toBeInTheDocument()
})
