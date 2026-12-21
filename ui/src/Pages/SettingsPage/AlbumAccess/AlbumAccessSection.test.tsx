import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { GraphQLError } from 'graphql'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import AlbumAccessSection from './AlbumAccessSection'
import {
  ALBUM_ACCESS_ALBUMS_QUERY,
  ALBUM_ACCESS_USERS_QUERY,
  AlbumAccessGrant,
  AlbumAccessUser,
  PRINCIPAL_ALBUM_ACL_QUERY,
  PrincipalAlbumACLQueryVariables,
  USER_ALBUM_ACCESS_QUERY,
  UserAlbumAccessQueryVariables,
} from './albumAccessQueries'
import {
  ALBUM_ACL_GROUPS_QUERY,
  AlbumACLEntry,
  AlbumPermission,
  DELETE_ALBUM_ACL_MUTATION,
  SET_ALBUM_ACL_MUTATION,
} from '../../../components/albumACL/aclQueries'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string,
      options?: Record<string, string | number>
    ) => {
      let text = fallback ?? key
      if (options) {
        for (const [optionKey, optionValue] of Object.entries(options)) {
          text = text.replace(`{{${optionKey}}}`, String(optionValue))
        }
      }
      return text
    },
    i18n: { language: 'en' },
  }),
}))

const USERS: AlbumAccessUser[] = [{ id: 'u1', username: 'alice', admin: false }]

const GROUPS = [{ id: 'g1', name: 'family' }]

const ALBUMS = [
  {
    id: 'a1',
    title: 'Family',
    filePath: '/lib/Family',
    parentAlbumId: null,
  },
  {
    id: 'a2',
    title: 'Trip',
    filePath: '/lib/Family/Trip',
    parentAlbumId: 'a1',
  },
  {
    id: 'a3',
    title: 'Orphan',
    filePath: '/lib/Orphan',
    parentAlbumId: 'missing',
  },
]

const MANAGER_PERMISSIONS: AlbumPermission[] = [
  'read',
  'download',
  'write',
  'share',
  'manage',
]

const baseMocks = (users: AlbumAccessUser[] = USERS) => [
  {
    request: { query: ALBUM_ACCESS_USERS_QUERY },
    result: { data: { user: users } },
  },
  {
    request: { query: ALBUM_ACL_GROUPS_QUERY },
    result: { data: { groups: GROUPS } },
  },
  {
    request: { query: ALBUM_ACCESS_ALBUMS_QUERY },
    result: { data: { myAlbums: ALBUMS } },
  },
]

const makeRule = (
  id: string,
  albumId: string,
  allow: AlbumPermission[],
  deny: AlbumPermission[] = []
): AlbumACLEntry => ({ id, albumId, allow, deny })

const principalMock = (
  variables: PrincipalAlbumACLQueryVariables,
  rules: AlbumACLEntry[]
) => ({
  request: { query: PRINCIPAL_ALBUM_ACL_QUERY, variables },
  result: { data: { principalAlbumACL: rules } },
})

const userAccessMock = (
  variables: UserAlbumAccessQueryVariables,
  grants: AlbumAccessGrant[]
) => ({
  request: { query: USER_ALBUM_ACCESS_QUERY, variables },
  result: { data: { userAlbumAccess: grants } },
})

const directGrant = (albumId: string): AlbumAccessGrant => ({
  albumId,
  source: 'direct',
  groupId: null,
  groupName: null,
  ruleAlbumId: albumId,
  inherited: false,
})

const groupGrant = (
  albumId: string,
  ruleAlbumId: string,
  inherited: boolean
): AlbumAccessGrant => ({
  albumId,
  source: 'group',
  groupId: 'g1',
  groupName: 'family',
  ruleAlbumId,
  inherited,
})

const setMock = (
  variables: Record<string, unknown>,
  result: AlbumACLEntry
) => ({
  request: { query: SET_ALBUM_ACL_MUTATION, variables },
  result: { data: { setAlbumACL: result } },
})

const deleteMock = (variables: Record<string, unknown>) => ({
  request: { query: DELETE_ALBUM_ACL_MUTATION, variables },
  result: { data: { deleteAlbumACL: true } },
})

const renderSection = (
  mocks: React.ComponentProps<typeof MockedProvider>['mocks']
) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <AlbumAccessSection />
    </MockedProvider>
  )

describe('AlbumAccessSection', () => {
  test('renders albums collapsed by default and toggles branches', async () => {
    renderSection([
      ...baseMocks(),
      principalMock({ userId: 'u1' }, []),
      userAccessMock({ userId: 'u1' }, []),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeEnabled())

    expect(screen.getByLabelText('Orphan')).toBeInTheDocument()
    expect(screen.queryByLabelText('Trip')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Expand Family' })
    ).toHaveAttribute('aria-expanded', 'false')

    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    expect(await screen.findByLabelText('Trip')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Collapse Family' })
    ).toHaveAttribute('aria-expanded', 'true')

    fireEvent.click(screen.getByRole('button', { name: 'Collapse Family' }))
    expect(screen.queryByLabelText('Trip')).not.toBeInTheDocument()
  })

  test('grants default viewer preset and removes on uncheck', async () => {
    const vars = { userId: 'u1' }
    const familyRule = makeRule('r1', 'a1', ['read'])
    const tripRule = makeRule('r2', 'a2', ['read'])
    renderSection([
      ...baseMocks(),
      principalMock(vars, []),
      userAccessMock(vars, []),
      setMock(
        { albumId: 'a1', userId: 'u1', allow: ['read'], deny: [] },
        familyRule
      ),
      setMock(
        { albumId: 'a2', userId: 'u1', allow: ['read'], deny: [] },
        tripRule
      ),
      principalMock(vars, [familyRule, tripRule]),
      userAccessMock(vars, [directGrant('a1'), directGrant('a2')]),
      deleteMock({ albumId: 'a1', userId: 'u1' }),
      deleteMock({ albumId: 'a2', userId: 'u1' }),
      principalMock(vars, []),
      userAccessMock(vars, []),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })

    await waitFor(() => expect(screen.getByLabelText('Family')).toBeEnabled())
    expect(screen.getByLabelText('Family')).not.toBeChecked()
    expect(screen.getByLabelText('Orphan')).not.toBeChecked()

    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeEnabled())
    expect(screen.getByLabelText('Trip')).not.toBeChecked()

    fireEvent.click(screen.getByLabelText('Family'))
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeChecked())
    expect(await screen.findByLabelText('Preset for Family')).toHaveValue(
      'viewer'
    )
    expect(screen.getByLabelText('Preset for Trip')).toHaveValue('viewer')
    await waitFor(() => {
      expect(screen.getByLabelText('Family')).toBeEnabled()
      expect(screen.getByLabelText('Trip')).toBeEnabled()
    })

    fireEvent.click(screen.getByLabelText('Family'))
    await waitFor(() =>
      expect(screen.getByLabelText('Family')).not.toBeChecked()
    )
    await waitFor(() => expect(screen.getByLabelText('Trip')).not.toBeChecked())
  })

  test('shows inherited badge, uses groupId and custom preset', async () => {
    const vars = { groupId: 'g1' }
    const initialRule = makeRule('gr1', 'a1', ['read'])
    const tripRule = makeRule('gr2', 'a2', ['read'])
    const orphanRule = makeRule('gr3', 'a3', ['read', 'write'])
    const customFamilyRule = makeRule('gr1', 'a1', ['read'], ['write'])
    const managerFamilyRule = makeRule('gr1', 'a1', MANAGER_PERMISSIONS)
    const managerTripRule = makeRule('gr2', 'a2', MANAGER_PERMISSIONS)

    renderSection([
      ...baseMocks(),
      principalMock(vars, [initialRule]),
      setMock(
        { albumId: 'a2', groupId: 'g1', allow: ['read'], deny: [] },
        tripRule
      ),
      principalMock(vars, [initialRule, tripRule]),
      setMock(
        { albumId: 'a3', groupId: 'g1', allow: ['read', 'write'], deny: [] },
        orphanRule
      ),
      principalMock(vars, [customFamilyRule, tripRule, orphanRule]),
      setMock(
        {
          albumId: 'a1',
          groupId: 'g1',
          allow: MANAGER_PERMISSIONS,
          deny: [],
        },
        managerFamilyRule
      ),
      setMock(
        {
          albumId: 'a2',
          groupId: 'g1',
          allow: MANAGER_PERMISSIONS,
          deny: [],
        },
        managerTripRule
      ),
      principalMock(vars, [managerFamilyRule, managerTripRule, orphanRule]),
    ])

    fireEvent.change(screen.getByLabelText('Principal type'), {
      target: { value: 'group' },
    })
    await screen.findByRole('option', { name: 'family' })
    fireEvent.change(screen.getByLabelText('Group'), {
      target: { value: 'g1' },
    })

    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeEnabled())
    expect(screen.getByLabelText('Trip')).not.toBeChecked()
    expect(screen.getByText('Inherited from "Family"')).toBeInTheDocument()
    expect(screen.getByLabelText('Orphan')).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText('Trip'))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeChecked())
    await waitFor(() => expect(screen.getByLabelText('Orphan')).toBeEnabled())

    fireEvent.change(screen.getByLabelText('Preset for new checkboxes'), {
      target: { value: 'editor' },
    })
    fireEvent.click(screen.getByLabelText('Orphan'))
    await waitFor(() => expect(screen.getByLabelText('Orphan')).toBeChecked())
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Family')).toHaveValue('custom')
    )
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Family')).toBeEnabled()
    )

    fireEvent.change(screen.getByLabelText('Preset for Family'), {
      target: { value: 'manager' },
    })
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Family')).toHaveValue('manager')
    )
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Trip')).toHaveValue('manager')
    )
  })

  test('overwrites existing descendant rules when checking parent', async () => {
    const vars = { userId: 'u1' }
    const tripManagerRule = makeRule('r2', 'a2', MANAGER_PERMISSIONS)
    const familyViewerRule = makeRule('r1', 'a1', ['read'])
    const tripViewerRule = makeRule('r2', 'a2', ['read'])

    renderSection([
      ...baseMocks(),
      principalMock(vars, [tripManagerRule]),
      userAccessMock(vars, [directGrant('a2')]),
      setMock(
        { albumId: 'a1', userId: 'u1', allow: ['read'], deny: [] },
        familyViewerRule
      ),
      setMock(
        { albumId: 'a2', userId: 'u1', allow: ['read'], deny: [] },
        tripViewerRule
      ),
      principalMock(vars, [familyViewerRule, tripViewerRule]),
      userAccessMock(vars, [directGrant('a1'), directGrant('a2')]),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))

    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeChecked())
    expect(screen.getByLabelText('Family')).not.toBeChecked()
    expect(screen.getByLabelText('Preset for Trip')).toHaveValue('manager')

    fireEvent.click(screen.getByLabelText('Family'))
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Family')).toHaveValue('viewer')
    )
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Trip')).toHaveValue('viewer')
    )
  })

  test('shows admin notice and checks all albums for administrators', async () => {
    renderSection([
      ...baseMocks([{ id: 'u1', username: 'alice', admin: true }]),
      principalMock({ userId: 'u1' }, []),
      userAccessMock({ userId: 'u1' }, [
        { albumId: 'a1', source: 'system_admin', inherited: false },
        { albumId: 'a2', source: 'system_admin', inherited: false },
        { albumId: 'a3', source: 'system_admin', inherited: false },
      ]),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })

    expect(
      await screen.findByText(
        'System administrators have access to all albums.'
      )
    ).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    expect(screen.getByLabelText('Family')).toBeDisabled()
    expect(screen.getByLabelText('Orphan')).toBeChecked()
    expect(screen.getByLabelText('Orphan')).toBeDisabled()
    expect(screen.getByText('3 of 3 albums')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeChecked())
    expect(screen.getByLabelText('Trip')).toBeDisabled()
  })

  test('shows effective group access for a user', async () => {
    renderSection([
      ...baseMocks(),
      principalMock({ userId: 'u1' }, []),
      userAccessMock({ userId: 'u1' }, [
        groupGrant('a1', 'a1', false),
        groupGrant('a2', 'a1', true),
      ]),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })

    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    expect(screen.getByLabelText('Family')).toBeDisabled()
    expect(screen.getByLabelText('Orphan')).not.toBeChecked()
    expect(screen.getByText('Access via group "family"')).toBeInTheDocument()
    expect(screen.getByText('2 of 3 albums')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeChecked())
    expect(screen.getByLabelText('Trip')).toBeDisabled()
    expect(
      screen.getByText('Inherited from "Family" via group "family"')
    ).toBeInTheDocument()
  })

  test('shows mutation error for a non-admin user', async () => {
    renderSection([
      ...baseMocks(),
      principalMock({ userId: 'u1' }, []),
      userAccessMock({ userId: 'u1' }, []),
      {
        request: {
          query: SET_ALBUM_ACL_MUTATION,
          variables: {
            albumId: 'a1',
            userId: 'u1',
            allow: ['read'],
            deny: [],
          },
        },
        result: { errors: [new GraphQLError('forbidden')] },
      },
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeEnabled())

    fireEvent.click(screen.getByLabelText('Family'))
    expect(
      await screen.findByText(/Could not save access rule: forbidden/)
    ).toBeInTheDocument()
    expect(screen.getByLabelText('Family')).not.toBeChecked()
  })

  test('reloads rules when returning to a user', async () => {
    const users = [
      { id: 'u1', username: 'alice', admin: false },
      { id: 'u2', username: 'bob', admin: false },
    ]
    const readRule = makeRule('r1', 'a1', ['read'])
    const managerRule = makeRule('r1', 'a1', MANAGER_PERMISSIONS)
    renderSection([
      ...baseMocks(users),
      principalMock({ userId: 'u1' }, [readRule]),
      userAccessMock({ userId: 'u1' }, [directGrant('a1')]),
      principalMock({ userId: 'u2' }, []),
      userAccessMock({ userId: 'u2' }, []),
      principalMock({ userId: 'u1' }, [managerRule]),
      userAccessMock({ userId: 'u1' }, [directGrant('a1')]),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeChecked())
    expect(screen.getByLabelText('Preset for Family')).toHaveValue('viewer')

    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u2' },
    })
    await waitFor(() => {
      expect(screen.getByLabelText('Family')).toBeEnabled()
      expect(screen.getByLabelText('Family')).not.toBeChecked()
    })

    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() =>
      expect(screen.getByLabelText('Preset for Family')).toHaveValue('manager')
    )
  })

  test('keeps a row locked while another row starts mutating', async () => {
    const vars = { userId: 'u1' }
    const familyRule = makeRule('r1', 'a1', ['read'])
    const tripRule = makeRule('r2', 'a2', ['read'])
    const orphanRule = makeRule('r3', 'a3', ['read'])
    renderSection([
      ...baseMocks(),
      principalMock(vars, []),
      userAccessMock(vars, []),
      setMock(
        { albumId: 'a1', userId: 'u1', allow: ['read'], deny: [] },
        familyRule
      ),
      setMock(
        { albumId: 'a2', userId: 'u1', allow: ['read'], deny: [] },
        tripRule
      ),
      setMock(
        { albumId: 'a3', userId: 'u1', allow: ['read'], deny: [] },
        orphanRule
      ),
      principalMock(vars, [familyRule, tripRule, orphanRule]),
      userAccessMock(vars, [
        directGrant('a1'),
        directGrant('a2'),
        directGrant('a3'),
      ]),
      principalMock(vars, [familyRule, tripRule, orphanRule]),
      userAccessMock(vars, [
        directGrant('a1'),
        directGrant('a2'),
        directGrant('a3'),
      ]),
    ])

    await screen.findByRole('option', { name: 'alice' })
    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: 'u1' },
    })
    await waitFor(() => expect(screen.getByLabelText('Family')).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Expand Family' }))
    await waitFor(() => expect(screen.getByLabelText('Trip')).toBeEnabled())

    fireEvent.click(screen.getByLabelText('Family'))
    expect(screen.getByLabelText('Family')).toBeDisabled()
    expect(screen.getByLabelText('Trip')).toBeDisabled()
    fireEvent.click(screen.getByLabelText('Orphan'))
    expect(screen.getByLabelText('Family')).toBeDisabled()
    expect(screen.getByLabelText('Trip')).toBeDisabled()
    expect(screen.getByLabelText('Orphan')).toBeDisabled()

    await waitFor(() => {
      expect(screen.getByLabelText('Family')).toBeEnabled()
      expect(screen.getByLabelText('Trip')).toBeEnabled()
      expect(screen.getByLabelText('Orphan')).toBeEnabled()
    })
  })
})
