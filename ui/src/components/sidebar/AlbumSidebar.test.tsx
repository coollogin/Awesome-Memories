import { MockedProvider } from '@apollo/client/testing'
import { act, fireEvent, render, screen } from '@testing-library/react'
import React, { useContext } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import * as authentication from '../../helpers/authentication'
import {
  ALBUM_PERMISSIONS,
  EffectiveAlbumPermission,
  MY_ALBUM_PERMISSIONS_QUERY,
} from '../albumACL/aclQueries'
import { ADMIN_QUERY } from '../layout/Layout'
import { SidebarContext, SidebarProvider } from './Sidebar'
import AlbumSidebar, { albumQuery } from './AlbumSidebar'
import { ALBUM_FACE_RECOGNITION_QUERY } from './AlbumFaceRecognitionSection'
import { SHARE_ALBUM_QUERY } from './Sharing'

vi.mock('../../helpers/authentication.ts')
vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback: string) => fallback ?? key,
    i18n: { language: 'en' },
  }),
}))

const authTokenMock = vi.mocked(authentication.authToken)
const ALBUM_ID = '42'

const permissionsFor = (
  allowedPermissions: string[]
): EffectiveAlbumPermission[] =>
  ALBUM_PERMISSIONS.map(permission => ({
    permission,
    allowed: allowedPermissions.includes(permission),
    source: 'direct',
    ruleId: null,
    groupId: null,
    groupName: null,
    ruleAlbumId: null,
    inherited: false,
  }))

const adminQueryMock = (admin: boolean) => ({
  request: { query: ADMIN_QUERY },
  result: { data: { myUser: { admin } } },
})

const albumQueryMock = {
  request: {
    query: albumQuery,
    variables: { id: ALBUM_ID },
  },
  result: {
    data: {
      album: {
        id: ALBUM_ID,
        title: 'Family',
      },
    },
  },
}

const permissionsQueryMock = (allowedPermissions: string[]) => ({
  request: {
    query: MY_ALBUM_PERMISSIONS_QUERY,
    variables: { albumId: ALBUM_ID },
  },
  result: {
    data: {
      myAlbumPermissions: permissionsFor(allowedPermissions),
    },
  },
})

const shareQueryMock = {
  request: {
    query: SHARE_ALBUM_QUERY,
    variables: { id: ALBUM_ID },
  },
  result: {
    data: {
      album: {
        id: ALBUM_ID,
        shares: [],
      },
    },
  },
}

const faceRecognitionQueryMock = {
  request: {
    query: ALBUM_FACE_RECOGNITION_QUERY,
    variables: { id: ALBUM_ID },
  },
  result: {
    data: {
      album: {
        id: ALBUM_ID,
        faceRecognitionMode: 'inherit',
        effectiveFaceRecognitionMode: 'enabled',
        faceRecognitionSourceAlbum: null,
      },
    },
  },
}

const SidebarHarness = () => {
  const { content, updateSidebar } = useContext(SidebarContext)

  return (
    <>
      <button
        type="button"
        onClick={() => updateSidebar(<AlbumSidebar albumId={ALBUM_ID} />)}
      >
        Open album options
      </button>
      <div data-testid="sidebar-content">{content}</div>
    </>
  )
}

beforeEach(() => {
  authTokenMock.mockImplementation(() => 'test-token')
  window.history.replaceState({}, '', `/album/${ALBUM_ID}`)
})

afterEach(() => {
  authTokenMock.mockReset()
  window.history.replaceState({}, '', '/')
})

describe('AlbumSidebar', () => {
  test('hides sharing controls and original download without permissions', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          adminQueryMock(false),
          albumQueryMock,
          permissionsQueryMock(['read']),
        ]}
      >
        <AlbumSidebar albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(await screen.findByText('Family')).toBeInTheDocument()
    await act(async () => {
      await new Promise(resolve => setTimeout(resolve, 10))
    })
    expect(screen.queryByText('Sharing options')).not.toBeInTheDocument()
    expect(screen.queryByText('Add shares')).not.toBeInTheDocument()
    expect(screen.queryByText('Originals')).not.toBeInTheDocument()
    expect(screen.getByText('Thumbnails')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Manage album access' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Reset cover photo')).not.toBeInTheDocument()
  })

  test('shows sharing controls and original download with share and download permissions', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          adminQueryMock(false),
          albumQueryMock,
          permissionsQueryMock(['read', 'download', 'share']),
          shareQueryMock,
        ]}
      >
        <AlbumSidebar albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(await screen.findByText('Sharing options')).toBeInTheDocument()
    expect(screen.getByText('Add shares')).toBeInTheDocument()
    expect(screen.getByText('Originals')).toBeInTheDocument()
    expect(screen.queryByText('Reset cover photo')).not.toBeInTheDocument()
  })

  test('admin opens album access and closes the sidebar', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          adminQueryMock(true),
          albumQueryMock,
          permissionsQueryMock(['read']),
          faceRecognitionQueryMock,
        ]}
      >
        <SidebarProvider>
          <SidebarHarness />
        </SidebarProvider>
      </MockedProvider>
    )

    fireEvent.click(screen.getByRole('button', { name: 'Open album options' }))
    expect(await screen.findByText('Family')).toBeInTheDocument()

    fireEvent.click(
      await screen.findByRole('button', { name: 'Manage album access' })
    )

    expect(window.location.search).toBe('?panel=acl')
    expect(screen.queryByText('Family')).not.toBeInTheDocument()
  })

  test('admin sees face recognition options in album options', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          adminQueryMock(true),
          albumQueryMock,
          permissionsQueryMock(['read']),
          faceRecognitionQueryMock,
        ]}
      >
        <AlbumSidebar albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(await screen.findByText('Family')).toBeInTheDocument()
    expect(await screen.findByLabelText('Face recognition')).toBeInTheDocument()
    expect(await screen.findByText('Enabled by default.')).toBeInTheDocument()
    expect(await screen.findByText('Reset cover photo')).toBeInTheDocument()
  })
})
