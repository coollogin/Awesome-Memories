import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { GraphQLError } from 'graphql'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import GroupsTable from './GroupsTable'
import {
  ADD_USER_TO_GROUP_MUTATION,
  CREATE_GROUP_MUTATION,
  DELETE_GROUP_MUTATION,
  GROUPS_QUERY,
  GroupData,
  GroupsQueryData,
  REMOVE_USER_FROM_GROUP_MUTATION,
  UPDATE_GROUP_MUTATION,
} from './groupQueries'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, fallback: string) => fallback ?? key,
    i18n: { language: 'en' },
  }),
}))

const USERS = [
  { id: 'u1', username: 'alice' },
  { id: 'u2', username: 'bob' },
]

const makeGroup = (overrides: Partial<GroupData> = {}): GroupData => ({
  id: 'g1',
  name: 'family',
  description: 'relatives',
  members: [],
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  ...overrides,
})

const groupsQueryMock = (data: GroupsQueryData) => ({
  request: { query: GROUPS_QUERY },
  result: { data },
})

describe('GroupsTable', () => {
  test('lists groups and validates and creates a new group', async () => {
    const created = makeGroup({
      id: 'g2',
      name: 'friends',
      description: 'close',
    })
    const initial: GroupsQueryData = { groups: [], user: USERS }

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock(initial),
          {
            request: {
              query: CREATE_GROUP_MUTATION,
              variables: { name: 'friends', description: 'close' },
            },
            result: { data: { createGroup: created } },
          },
          groupsQueryMock({ groups: [created], user: USERS }),
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    expect(await screen.findByText('No groups')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'New group' }))
    fireEvent.click(screen.getByRole('button', { name: 'Create group' }))
    expect(await screen.findByText('Enter a group name')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Name'), {
      target: { value: 'friends' },
    })
    fireEvent.change(screen.getByLabelText('Description'), {
      target: { value: 'close' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create group' }))

    expect(await screen.findByText('friends')).toBeInTheDocument()
    expect(screen.getByText('close')).toBeInTheDocument()
  })

  test('shows inline create error', async () => {
    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock({ groups: [], user: [] }),
          {
            request: {
              query: CREATE_GROUP_MUTATION,
              variables: { name: 'family', description: null },
            },
            result: { errors: [new GraphQLError('forbidden')] },
          },
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    await screen.findByText('No groups')
    fireEvent.click(screen.getByRole('button', { name: 'New group' }))
    fireEvent.change(screen.getByLabelText('Name'), {
      target: { value: 'family' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create group' }))

    expect(
      await screen.findByText(/Could not create group: .*forbidden/)
    ).toBeInTheDocument()
  })

  test('edits a group and clears its description', async () => {
    const group = makeGroup({
      members: [{ id: 'u1', username: 'alice' }],
    })
    const updated = makeGroup({
      name: 'relatives',
      description: null,
      members: [{ id: 'u1', username: 'alice' }],
    })

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock({ groups: [group], user: USERS }),
          {
            request: {
              query: UPDATE_GROUP_MUTATION,
              variables: {
                id: 'g1',
                name: 'relatives',
                description: '',
              },
            },
            result: { data: { updateGroup: updated } },
          },
          groupsQueryMock({ groups: [updated], user: USERS }),
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    expect(await screen.findByText('family')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    expect(screen.getByLabelText('Name')).toHaveValue('family')
    expect(screen.getByLabelText('Description')).toHaveValue('relatives')

    fireEvent.change(screen.getByLabelText('Name'), {
      target: { value: 'relatives' },
    })
    fireEvent.change(screen.getByLabelText('Description'), {
      target: { value: '' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByText('relatives')).toBeInTheDocument()
    expect(screen.getByText('alice')).toBeInTheDocument()
    await waitFor(() =>
      expect(screen.queryByText('family')).not.toBeInTheDocument()
    )
  })

  test('does not show avatar circles for group members', async () => {
    const group = makeGroup({
      members: [
        { id: 'u1', username: 'alice' },
        { id: 'u2', username: 'bob' },
      ],
    })

    render(
      <MockedProvider
        addTypename={false}
        mocks={[groupsQueryMock({ groups: [group], user: USERS })]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    expect(await screen.findByText('alice')).toBeInTheDocument()
    expect(screen.getByText('bob')).toBeInTheDocument()
    expect(screen.queryByText('A')).not.toBeInTheDocument()
    expect(screen.queryByText('B')).not.toBeInTheDocument()
    expect(document.querySelector('.bg-gradient-to-br')).not.toBeInTheDocument()
  })

  test('adds and removes group members', async () => {
    const emptyGroup = makeGroup()
    const withBob = makeGroup({
      members: [{ id: 'u2', username: 'bob' }],
    })
    const withAliceAndBob = makeGroup({
      members: [
        { id: 'u1', username: 'alice' },
        { id: 'u2', username: 'bob' },
      ],
    })

    const { unmount } = render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock({ groups: [emptyGroup], user: USERS }),
          {
            request: {
              query: ADD_USER_TO_GROUP_MUTATION,
              variables: { groupId: 'g1', userId: 'u2' },
            },
            result: { data: { addUserToGroup: withBob } },
          },
          groupsQueryMock({ groups: [withBob], user: USERS }),
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    expect(await screen.findByText('No members')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Select user'), {
      target: { value: 'u2' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add member' }))

    expect(
      await screen.findByRole('button', { name: 'Remove bob' })
    ).toBeInTheDocument()
    unmount()

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock({ groups: [withAliceAndBob], user: USERS }),
          {
            request: {
              query: REMOVE_USER_FROM_GROUP_MUTATION,
              variables: { groupId: 'g1', userId: 'u1' },
            },
            result: { data: { removeUserFromGroup: withBob } },
          },
          groupsQueryMock({ groups: [withBob], user: USERS }),
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    fireEvent.click(await screen.findByRole('button', { name: 'Remove alice' }))

    await waitFor(() =>
      expect(
        screen.queryByRole('button', { name: 'Remove alice' })
      ).not.toBeInTheDocument()
    )
    expect(
      screen.getByRole('button', { name: 'Remove bob' })
    ).toBeInTheDocument()
  })

  test('deletes a group after confirmation', async () => {
    const group = makeGroup()

    render(
      <MockedProvider
        addTypename={false}
        mocks={[
          groupsQueryMock({ groups: [group], user: USERS }),
          {
            request: {
              query: DELETE_GROUP_MUTATION,
              variables: { id: 'g1' },
            },
            result: { data: { deleteGroup: group } },
          },
          groupsQueryMock({ groups: [], user: USERS }),
        ]}
      >
        <GroupsTable />
      </MockedProvider>
    )

    expect(await screen.findByText('family')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    expect(await screen.findByText('Delete group family')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Delete family' }))

    expect(await screen.findByText('No groups')).toBeInTheDocument()
  })
})
