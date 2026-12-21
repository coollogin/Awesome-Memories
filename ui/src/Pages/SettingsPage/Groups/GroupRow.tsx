import React, { useState } from 'react'
import { useMutation } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import Dropdown from '../../../primitives/form/Dropdown'
import { TextField } from '../../../primitives/form/Input'
import Modal from '../../../primitives/Modal'
import { SettingsButton, SettingsIconButton } from '../SettingsPanel'
import ActionIcon from '../SettingsIcons'
import {
  ADD_USER_TO_GROUP_MUTATION,
  AddUserToGroupMutationData,
  AddUserToGroupMutationVariables,
  DELETE_GROUP_MUTATION,
  DeleteGroupMutationData,
  DeleteGroupMutationVariables,
  GroupData,
  GroupMemberData,
  REMOVE_USER_FROM_GROUP_MUTATION,
  RemoveUserFromGroupMutationData,
  RemoveUserFromGroupMutationVariables,
  UPDATE_GROUP_MUTATION,
  UpdateGroupMutationData,
  UpdateGroupMutationVariables,
} from './groupQueries'

type GroupRowProps = {
  group: GroupData
  users: GroupMemberData[]
  refetchGroups(): void
}

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const cellClass = 'block px-5 py-2.5 md:table-cell md:px-5 md:py-3 md:align-top'

const GroupRow = ({ group, users, refetchGroups }: GroupRowProps) => {
  const { t } = useTranslation()
  const [editing, setEditing] = useState(false)
  const [name, setName] = useState(group.name)
  const [description, setDescription] = useState(group.description ?? '')
  const [selectedMemberId, setSelectedMemberId] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)

  const [updateGroup, { loading: updating }] = useMutation<
    UpdateGroupMutationData,
    UpdateGroupMutationVariables
  >(UPDATE_GROUP_MUTATION)
  const [deleteGroup, { loading: deleting }] = useMutation<
    DeleteGroupMutationData,
    DeleteGroupMutationVariables
  >(DELETE_GROUP_MUTATION)
  const [addUserToGroup, { loading: addingMember }] = useMutation<
    AddUserToGroupMutationData,
    AddUserToGroupMutationVariables
  >(ADD_USER_TO_GROUP_MUTATION)
  const [removeUserFromGroup, { loading: removingMember }] = useMutation<
    RemoveUserFromGroupMutationData,
    RemoveUserFromGroupMutationVariables
  >(REMOVE_USER_FROM_GROUP_MUTATION)

  const memberIds = new Set(group.members.map(member => member.id))
  const availableUsers = users.filter(user => !memberIds.has(user.id))
  const memberItems = [
    {
      value: '',
      label: t('settings.groups.select_member', 'Select user'),
    },
    ...availableUsers.map(user => ({
      value: user.id,
      label: user.username,
    })),
  ]

  const startEdit = () => {
    setName(group.name)
    setDescription(group.description ?? '')
    setActionError(null)
    setEditing(true)
  }

  const cancelEdit = () => {
    setName(group.name)
    setDescription(group.description ?? '')
    setActionError(null)
    setEditing(false)
  }

  const saveGroup = async () => {
    setActionError(null)
    const trimmedName = name.trim()
    if (!trimmedName) {
      setActionError(t('settings.groups.name_required', 'Enter a group name'))
      return
    }
    try {
      await updateGroup({
        variables: {
          id: group.id,
          name: trimmedName,
          description: description.trim(),
        },
      })
      setEditing(false)
      refetchGroups()
    } catch (mutationError) {
      setActionError(
        `${t(
          'settings.groups.update_error',
          'Could not update group'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  const removeGroup = async () => {
    setConfirmDelete(false)
    setActionError(null)
    try {
      await deleteGroup({ variables: { id: group.id } })
      refetchGroups()
    } catch (mutationError) {
      setActionError(
        `${t(
          'settings.groups.delete_error',
          'Could not delete group'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  const addMember = async () => {
    if (!selectedMemberId) return
    setActionError(null)
    try {
      await addUserToGroup({
        variables: { groupId: group.id, userId: selectedMemberId },
      })
      setSelectedMemberId('')
      refetchGroups()
    } catch (mutationError) {
      setActionError(
        `${t(
          'settings.groups.add_member_error',
          'Could not add member'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  const removeMember = async (userId: string) => {
    setActionError(null)
    try {
      await removeUserFromGroup({
        variables: { groupId: group.id, userId },
      })
      refetchGroups()
    } catch (mutationError) {
      setActionError(
        `${t(
          'settings.groups.remove_member_error',
          'Could not remove member'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  return (
    <tr className="flex flex-col gap-2 py-3 md:table-row md:py-0">
      <td className={cellClass}>
        {editing ? (
          <TextField
            label={t('settings.groups.name', 'Name')}
            value={name}
            onChange={event => setName(event.target.value)}
            wrapperClassName="w-full"
            fullWidth
          />
        ) : (
          <span className="font-semibold text-gray-900 dark:text-dark-text">
            {group.name}
          </span>
        )}
      </td>
      <td className={cellClass}>
        {editing ? (
          <TextField
            label={t('settings.groups.description_field', 'Description')}
            value={description}
            onChange={event => setDescription(event.target.value)}
            wrapperClassName="w-full"
            fullWidth
          />
        ) : (
          <span className="text-gray-600 dark:text-gray-300">
            {group.description || '—'}
          </span>
        )}
      </td>
      <td className={cellClass}>
        <span className="text-xs font-medium text-gray-500 dark:text-gray-400">
          {t('settings.groups.members_count', '{{count}} members', {
            count: group.members.length,
          })}
        </span>

        {group.members.length === 0 ? (
          <span className="mt-1 block text-xs italic text-gray-400 dark:text-gray-500">
            {t('settings.groups.no_members', 'No members')}
          </span>
        ) : (
          <ul className="mt-1.5 flex flex-wrap gap-1.5">
            {group.members.map(member => (
              <li
                key={member.id}
                className="flex items-center gap-1 rounded-full bg-gray-100 py-0.5 pl-2.5 pr-1 text-xs text-gray-700 dark:bg-dark-bg dark:text-gray-200"
              >
                <span>{member.username}</span>
                {!editing && (
                  <button
                    type="button"
                    disabled={removingMember}
                    aria-label={`${t(
                      'settings.groups.remove_member',
                      'Remove'
                    )} ${member.username}`}
                    title={t('settings.groups.remove_member', 'Remove')}
                    onClick={() => {
                      void removeMember(member.id)
                    }}
                    className="rounded-full p-0.5 text-gray-400 outline-none hover:bg-red-50 hover:text-red-600 focus-visible:ring-2 focus-visible:ring-red-300 disabled:opacity-50 dark:hover:bg-red-500/10 dark:hover:text-red-400"
                  >
                    <svg
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={2.2}
                      strokeLinecap="round"
                      className="h-3 w-3"
                      aria-hidden="true"
                    >
                      <path d="M6 6l12 12M18 6 6 18" />
                    </svg>
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}

        {!editing && availableUsers.length > 0 && (
          <div className="mt-2 flex flex-wrap items-center gap-2">
            <Dropdown
              aria-label={t('settings.groups.member_select', 'Select user')}
              items={memberItems}
              selected={selectedMemberId}
              setSelected={setSelectedMemberId}
              className="text-xs"
            />
            <SettingsButton
              size="sm"
              variant="subtle"
              disabled={!selectedMemberId || addingMember}
              onClick={() => {
                void addMember()
              }}
            >
              {t('settings.groups.add_member', 'Add member')}
            </SettingsButton>
          </div>
        )}
        {!editing && availableUsers.length === 0 && (
          <div className="mt-2 text-xs text-gray-500 dark:text-gray-400">
            {t('settings.groups.no_available_users', 'No users to add')}
          </div>
        )}
      </td>
      <td className={`${cellClass} text-right`}>
        {editing ? (
          <div className="flex justify-end gap-2">
            <SettingsButton
              size="sm"
              variant="ghost"
              disabled={updating}
              onClick={cancelEdit}
            >
              {t('general.action.cancel', 'Cancel')}
            </SettingsButton>
            <SettingsButton
              size="sm"
              variant="primary"
              disabled={updating}
              onClick={() => {
                void saveGroup()
              }}
            >
              {t('settings.groups.save', 'Save')}
            </SettingsButton>
          </div>
        ) : (
          <div className="flex flex-col items-end gap-1">
            <div className="flex items-center justify-end gap-0.5">
              <SettingsIconButton
                aria-label={t('settings.groups.edit', 'Edit')}
                title={t('settings.groups.edit', 'Edit')}
                onClick={startEdit}
              >
                <ActionIcon name="edit" />
              </SettingsIconButton>
              <SettingsIconButton
                danger
                aria-label={t('settings.groups.delete', 'Delete')}
                title={t('settings.groups.delete', 'Delete')}
                disabled={deleting}
                onClick={() => setConfirmDelete(true)}
              >
                <ActionIcon name="trash" />
              </SettingsIconButton>
            </div>
            <Modal
              open={confirmDelete}
              onClose={() => setConfirmDelete(false)}
              title={`${t(
                'settings.groups.confirm_delete_title',
                'Delete group'
              )} ${group.name}`}
              description={t(
                'settings.groups.confirm_delete_description',
                'This also removes its members and album rules.'
              )}
              actions={[
                {
                  key: 'cancel',
                  label: t('general.action.cancel', 'Cancel'),
                  onClick: () => setConfirmDelete(false),
                },
                {
                  key: 'delete',
                  label: `${t('settings.groups.delete', 'Delete')} ${
                    group.name
                  }`,
                  variant: 'negative',
                  onClick: () => {
                    void removeGroup()
                  },
                },
              ]}
            />
          </div>
        )}
        {actionError && (
          <div
            role="alert"
            className="mt-1 text-xs text-red-600 dark:text-red-400"
          >
            {actionError}
          </div>
        )}
      </td>
    </tr>
  )
}

export default GroupRow
