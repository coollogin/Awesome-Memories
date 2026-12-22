import { MockedProvider } from '@apollo/client/testing'
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { GraphQLError } from 'graphql'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import AlbumACLPanel from './AlbumACLPanel'
import {
  ACL_PRESET_ALLOW,
  ALBUM_ACL_GROUPS_QUERY,
  ALBUM_ACL_QUERY,
  ALBUM_ACL_USERS_QUERY,
  ALBUM_PERMISSIONS,
  AlbumACLEntry,
  AlbumACLQueryData,
  AlbumPermission,
  DELETE_ALBUM_ACL_MUTATION,
  EFFECTIVE_ALBUM_PERMISSIONS_QUERY,
  EffectiveAlbumPermission,
  SET_ALBUM_ACL_MUTATION,
} from './aclQueries'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback: string) => fallback ?? key,
    i18n: { language: 'en' },
  }),
}))

const ALBUM_ID = 'album-1'

const permissionsFromSource = (
  source: string,
  allowed = true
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

const makeEntry = (
  id: string,
  userId: string,
  username: string,
  allow: AlbumPermission[],
  deny: AlbumPermission[] = []
): AlbumACLEntry => ({
  id,
  albumId: ALBUM_ID,
  user: { id: userId, username },
  group: null,
  allow,
  deny,
})

const makeGroupEntry = (
  id: string,
  groupId: string,
  groupName: string,
  allow: AlbumPermission[],
  deny: AlbumPermission[] = []
): AlbumACLEntry => ({
  id,
  albumId: ALBUM_ID,
  user: null,
  group: { id: groupId, name: groupName },
  allow,
  deny,
})

const makeAclData = (
  albumACL: AlbumACLEntry[],
  myAlbumPermissions: EffectiveAlbumPermission[],
  admin = false
): AlbumACLQueryData => ({
  albumACL,
  myAlbumPermissions,
  myUser: { id: 'current-user', admin },
})

const aclQueryMock = (data: AlbumACLQueryData) => ({
  request: {
    query: ALBUM_ACL_QUERY,
    variables: { albumId: ALBUM_ID },
  },
  result: { data },
})

const groupsQueryMock = (groups: { id: string; name: string }[] = []) => ({
  request: { query: ALBUM_ACL_GROUPS_QUERY },
  result: { data: { groups } },
})

const usersQueryMock = (users: { id: string; username: string }[] = []) => ({
  request: { query: ALBUM_ACL_USERS_QUERY },
  result: { data: { user: users } },
})

const setRuleMock = (
  userId: string,
  allow: AlbumPermission[],
  deny: AlbumPermission[],
  result: AlbumACLEntry
) => ({
  request: {
    query: SET_ALBUM_ACL_MUTATION,
    variables: {
      albumId: ALBUM_ID,
      userId,
      allow,
      deny,
    },
  },
  result: { data: { setAlbumACL: result } },
})

const setGroupRuleMock = (
  groupId: string,
  allow: AlbumPermission[],
  deny: AlbumPermission[],
  result: AlbumACLEntry
) => ({
  request: {
    query: SET_ALBUM_ACL_MUTATION,
    variables: {
      albumId: ALBUM_ID,
      groupId,
      allow,
      deny,
    },
  },
  result: { data: { setAlbumACL: result } },
})

const deleteRuleMock = (userId: string) => ({
  request: {
    query: DELETE_ALBUM_ACL_MUTATION,
    variables: { albumId: ALBUM_ID, userId },
  },
  result: { data: { deleteAlbumACL: true } },
})

const deleteGroupRuleMock = (groupId: string) => ({
  request: {
    query: DELETE_ALBUM_ACL_MUTATION,
    variables: { albumId: ALBUM_ID, groupId },
  },
  result: { data: { deleteAlbumACL: true } },
})

describe('AlbumACLPanel', () => {
  test('permission presets map to the expected allow masks', () => {
    expect(ACL_PRESET_ALLOW).toEqual({
      viewer: ['read'],
      viewer_download: ['read', 'download'],
      editor: ['read', 'write'],
      manager: ['read', 'download', 'write', 'share', 'manage'],
    })
  })

  test('admin sees direct rules and saves a rule with the selected preset', async () => {
    const existing = makeEntry('rule-1', '2', 'alice', ['read', 'write'])
    const adminPermissions = permissionsFromSource('direct')
    const created = makeEntry('rule-2', '7', '7', ALBUM_PERMISSIONS)

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(makeAclData([existing], adminPermissions, true)),
          usersQueryMock([
            { id: '2', username: 'alice' },
            { id: '7', username: '7' },
          ]),
          groupsQueryMock(),
          setRuleMock('7', ALBUM_PERMISSIONS, [], created),
          aclQueryMock(
            makeAclData([existing, created], adminPermissions, true)
          ),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(
      await screen.findByRole('button', { name: 'Edit ACL for alice' })
    ).toBeInTheDocument()
    expect(screen.getByText('alice')).toBeInTheDocument()
    expect(screen.getByText('Write')).toBeInTheDocument()
    expect(
      screen.getByText(
        'ACL rules do not keep an album available if its root path is missing.'
      )
    ).toBeInTheDocument()
    expect(screen.getByText('Effective permissions')).toBeInTheDocument()
    expect(await screen.findByLabelText('User')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Permission preset'), {
      target: { value: 'manager' },
    })

    for (const permission of ['Read', 'Download', 'Write', 'Share', 'Manage']) {
      expect(screen.getByLabelText(`Allow ${permission}`)).toBeChecked()
    }

    fireEvent.change(screen.getByLabelText('User'), {
      target: { value: '7' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))

    expect(
      await screen.findByRole('button', { name: 'Edit ACL for 7' })
    ).toBeInTheDocument()
  })

  test('admin can create, edit and delete group rules using group ID', async () => {
    const adminPermissions = permissionsFromSource('direct')
    const groupEntry = makeGroupEntry('rule-g1', '5', 'family', ['read'])

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(makeAclData([], adminPermissions, true)),
          setGroupRuleMock('5', ['read'], [], groupEntry),
          aclQueryMock(makeAclData([groupEntry], adminPermissions, true)),
          deleteGroupRuleMock('5'),
          aclQueryMock(makeAclData([], adminPermissions, true)),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    await screen.findByText('No direct ACL rules')

    fireEvent.change(screen.getByLabelText('Principal type'), {
      target: { value: 'group' },
    })
    expect(screen.getByLabelText('Group ID')).toHaveValue('')

    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))
    expect(
      await screen.findByText('Select or enter a group')
    ).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Group ID'), {
      target: { value: '5' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))

    const editGroup = await screen.findByRole('button', {
      name: 'Edit ACL for family',
    })
    const groupRow = editGroup.closest('tr') as HTMLElement
    expect(within(groupRow).getByText('family')).toBeInTheDocument()
    expect(within(groupRow).getByText('Group')).toBeInTheDocument()
    expect(within(groupRow).getByText('Read')).toBeInTheDocument()

    fireEvent.click(editGroup)
    expect(screen.getByLabelText('Principal type')).toHaveValue('group')
    expect(screen.getByLabelText('Group ID')).toHaveValue('5')

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete ACL for family' })
    )
    await waitFor(
      () =>
        expect(
          screen.queryByRole('button', { name: 'Edit ACL for family' })
        ).not.toBeInTheDocument(),
      { timeout: 5000 }
    )
    expect(screen.getByText('No direct ACL rules')).toBeInTheDocument()
  })

  test('admin can edit and delete direct rules', async () => {
    const alice = makeEntry('rule-1', '2', 'alice', ['read', 'write'])
    const bob = makeEntry('rule-2', '3', 'bob', ['read'], ['share'])
    const editedAlice = makeEntry('rule-1', '2', 'alice', ['read'])
    const adminPermissions = permissionsFromSource('direct')

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(makeAclData([alice, bob], adminPermissions, true)),
          usersQueryMock([
            { id: '2', username: 'alice' },
            { id: '3', username: 'bob' },
          ]),
          groupsQueryMock(),
          setRuleMock('2', ['read'], [], editedAlice),
          aclQueryMock(makeAclData([editedAlice, bob], adminPermissions, true)),
          deleteRuleMock('3'),
          aclQueryMock(makeAclData([editedAlice], adminPermissions, true)),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    fireEvent.click(
      await screen.findByRole('button', { name: 'Edit ACL for alice' })
    )

    expect(await screen.findByLabelText('User')).toHaveValue('2')
    expect(screen.getByLabelText('Permission preset')).toHaveValue('editor')

    fireEvent.click(screen.getByLabelText('Allow Write'))

    expect(screen.getByLabelText('Allow Write')).not.toBeChecked()
    expect(screen.getByLabelText('Permission preset')).toHaveValue('custom')

    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))

    await waitFor(() => {
      const row = screen
        .getByRole('button', { name: 'Edit ACL for alice' })
        .closest('tr') as HTMLElement
      expect(within(row).queryByText('Write')).not.toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('button', { name: 'Delete ACL for bob' }))

    await waitFor(
      () =>
        expect(
          screen.queryByRole('button', { name: 'Edit ACL for bob' })
        ).not.toBeInTheDocument(),
      { timeout: 5000 }
    )
  })

  test('admin sees save and delete errors', async () => {
    const alice = makeEntry('rule-1', '2', 'alice', ['read'])
    const adminPermissions = permissionsFromSource('direct')

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(makeAclData([alice], adminPermissions, true)),
          usersQueryMock([
            { id: '2', username: 'alice' },
            { id: '9', username: 'new-user' },
          ]),
          groupsQueryMock(),
          {
            request: {
              query: SET_ALBUM_ACL_MUTATION,
              variables: {
                albumId: ALBUM_ID,
                userId: '9',
                allow: ['read'],
                deny: [],
              },
            },
            result: { errors: [new GraphQLError('forbidden')] },
          },
          {
            request: {
              query: DELETE_ALBUM_ACL_MUTATION,
              variables: { albumId: ALBUM_ID, userId: '2' },
            },
            result: { errors: [new GraphQLError('forbidden')] },
          },
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    await screen.findByRole('button', { name: 'Edit ACL for alice' })

    fireEvent.change(await screen.findByLabelText('User'), {
      target: { value: '9' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))

    expect(
      await screen.findByText(/Could not save ACL rule: .*forbidden/)
    ).toBeInTheDocument()

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete ACL for alice' })
    )

    expect(
      await screen.findByText(/Could not delete ACL rule: .*forbidden/)
    ).toBeInTheDocument()
  })

  test('shows legacy owner badge when permissions come from legacy owner', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(
            makeAclData([], permissionsFromSource('legacy_owner'), true)
          ),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(await screen.findByText('Legacy owner')).toBeInTheDocument()
    expect(screen.getByText('No direct ACL rules')).toBeInTheDocument()
  })

  test('does not render panel for a non-admin user', async () => {
    const { container } = render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(makeAclData([], permissionsFromSource('direct'), false)),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    await act(async () => {
      await new Promise(resolve => setTimeout(resolve, 10))
    })

    expect(container).toBeEmptyDOMElement()
  })

  test('admin sees effective permissions with group inheritance explanation', async () => {
    const directRule = makeEntry('rule-1', '2', 'alice', ['read'])
    const groupRule = makeGroupEntry('rule-g1', 'g1', 'family', ['read'])
    const users = [
      { id: '2', username: 'alice' },
      { id: '3', username: 'bob' },
    ]
    const effectivePermissions: EffectiveAlbumPermission[] = [
      {
        permission: 'read',
        allowed: true,
        source: 'group',
        ruleId: 'rule-g1',
        groupId: 'g1',
        groupName: 'family',
        ruleAlbumId: 'root-1',
        inherited: true,
      },
      {
        permission: 'download',
        allowed: true,
        source: 'direct',
        ruleId: 'rule-1',
        groupId: null,
        groupName: null,
        ruleAlbumId: ALBUM_ID,
        inherited: false,
      },
      {
        permission: 'write',
        allowed: false,
        source: 'default_deny',
        ruleId: null,
        groupId: null,
        groupName: null,
        ruleAlbumId: null,
        inherited: false,
      },
      {
        permission: 'share',
        allowed: false,
        source: 'default_deny',
        ruleId: null,
        groupId: null,
        groupName: null,
        ruleAlbumId: null,
        inherited: false,
      },
      {
        permission: 'manage',
        allowed: false,
        source: 'default_deny',
        ruleId: null,
        groupId: null,
        groupName: null,
        ruleAlbumId: null,
        inherited: false,
      },
    ]

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(
            makeAclData(
              [directRule, groupRule],
              permissionsFromSource('system_admin'),
              true
            )
          ),
          {
            request: { query: ALBUM_ACL_USERS_QUERY },
            result: { data: { user: users } },
          },
          groupsQueryMock(),
          {
            request: {
              query: EFFECTIVE_ALBUM_PERMISSIONS_QUERY,
              variables: { userId: '2', albumId: ALBUM_ID },
            },
            result: {
              data: { effectiveAlbumPermissions: effectivePermissions },
            },
          },
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    expect(await screen.findByText('Effective permissions')).toBeInTheDocument()
    expect(
      await screen.findByRole('button', { name: 'Edit ACL for family' })
    ).toBeInTheDocument()
    const groupRuleRow = screen
      .getByRole('button', { name: 'Edit ACL for family' })
      .closest('tr') as HTMLElement
    expect(within(groupRuleRow).getByText('Group')).toBeInTheDocument()

    expect(await screen.findByLabelText('User')).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'alice' })).toBeInTheDocument()

    const albumIdInput = screen.getByLabelText('Album ID')
    expect(albumIdInput).toBeDisabled()
    expect(albumIdInput).toHaveValue(ALBUM_ID)

    fireEvent.change(screen.getByLabelText('User ID'), {
      target: { value: '2' },
    })
    fireEvent.click(
      screen.getByRole('button', { name: 'View effective permissions' })
    )

    const groupSourceCell = await screen.findByText('Group rule')
    const effectiveTable = groupSourceCell.closest('table') as HTMLElement
    const rows = within(effectiveTable).getAllByRole('row')

    expect(rows).toHaveLength(6)
    expect(within(rows[1]).getByText('Read')).toBeInTheDocument()
    expect(within(rows[1]).getByText('Allowed')).toBeInTheDocument()
    expect(within(rows[1]).getByText('Group rule')).toBeInTheDocument()
    expect(
      within(rows[1]).getByText('family · Inherited from album #root-1')
    ).toBeInTheDocument()
    expect(within(rows[2]).getByText('Direct rule')).toBeInTheDocument()
    expect(
      within(rows[2]).getByText('Applied on this album')
    ).toBeInTheDocument()
    expect(within(rows[3]).getByText('Default deny')).toBeInTheDocument()
    expect(within(rows[3]).getByText('—')).toBeInTheDocument()
  })

  test('admin can select a group from the dropdown and save a group rule', async () => {
    const groupEntry = makeGroupEntry('rule-g1', 'g1', 'family', ['read'])

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          aclQueryMock(
            makeAclData([], permissionsFromSource('system_admin'), true)
          ),
          {
            request: { query: ALBUM_ACL_USERS_QUERY },
            result: {
              data: {
                user: [{ id: '2', username: 'alice' }],
              },
            },
          },
          groupsQueryMock([{ id: 'g1', name: 'family' }]),
          setGroupRuleMock('g1', ['read'], [], groupEntry),
          aclQueryMock(
            makeAclData(
              [groupEntry],
              permissionsFromSource('system_admin'),
              true
            )
          ),
        ]}
      >
        <AlbumACLPanel albumId={ALBUM_ID} />
      </MockedProvider>
    )

    await screen.findByLabelText('User')
    fireEvent.change(screen.getByLabelText('Principal type'), {
      target: { value: 'group' },
    })

    expect(
      await screen.findByRole('option', { name: 'family' })
    ).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Group'), {
      target: { value: 'g1' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save rule' }))

    expect(
      await screen.findByRole('button', { name: 'Edit ACL for family' })
    ).toBeInTheDocument()
  })
})
