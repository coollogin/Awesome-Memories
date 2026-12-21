import React, { useState } from 'react'
import { useMutation, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import { TextField } from '../../../primitives/form/Input'
import Loader from '../../../primitives/Loader'
import SettingsPanel, { SettingsButton } from '../SettingsPanel'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'
import GroupRow from './GroupRow'
import ActionIcon from '../SettingsIcons'
import {
  CREATE_GROUP_MUTATION,
  CreateGroupMutationData,
  CreateGroupMutationVariables,
  GROUPS_QUERY,
  GroupsQueryData,
} from './groupQueries'

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const cellClass = 'block px-5 py-2.5 md:table-cell md:px-5 md:py-3 md:align-top'

const GroupsTable = () => {
  const { t } = useTranslation()
  const [showAddGroup, setShowAddGroup] = useState(false)
  const [newName, setNewName] = useState('')
  const [newDescription, setNewDescription] = useState('')
  const [addError, setAddError] = useState<string | null>(null)

  const { loading, error, data, refetch } =
    useQuery<GroupsQueryData>(GROUPS_QUERY)

  const [createGroup, { loading: creating }] = useMutation<
    CreateGroupMutationData,
    CreateGroupMutationVariables
  >(CREATE_GROUP_MUTATION)

  const title = t('settings.groups.title', 'Groups')
  const description = t(
    'settings.groups.description',
    'Organize users into groups and assign album access to groups.'
  )

  if (error) {
    return (
      <SettingsPanel
        id="groups"
        tone="amber"
        icon={<SettingsSectionIcon name="groups" className="h-5 w-5" />}
        title={title}
        description={description}
      >
        <p role="alert" className="text-sm text-red-600 dark:text-red-400">
          {`${t('settings.groups.load_error', 'Could not load groups')}: ${
            error.message
          }`}
        </p>
      </SettingsPanel>
    )
  }

  const groups = data?.groups ?? []
  const users = data?.user ?? []

  const closeAdd = () => {
    setShowAddGroup(false)
    setNewName('')
    setNewDescription('')
    setAddError(null)
  }

  const submitAdd = async () => {
    setAddError(null)
    const trimmedName = newName.trim()
    if (!trimmedName) {
      setAddError(t('settings.groups.name_required', 'Enter a group name'))
      return
    }
    try {
      await createGroup({
        variables: {
          name: trimmedName,
          description: newDescription.trim() || null,
        },
      })
      closeAdd()
      refetch()
    } catch (mutationError) {
      setAddError(
        `${t(
          'settings.groups.create_error',
          'Could not create group'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  return (
    <SettingsPanel
      id="groups"
      tone="amber"
      icon={<SettingsSectionIcon name="groups" className="h-5 w-5" />}
      title={title}
      description={description}
      action={
        <SettingsButton
          variant="primary"
          size="sm"
          disabled={showAddGroup}
          onClick={() => {
            setAddError(null)
            setShowAddGroup(true)
          }}
        >
          <ActionIcon name="plus" className="h-3.5 w-3.5" />
          {t('settings.groups.new_group', 'New group')}
        </SettingsButton>
      }
      flush
    >
      <Loader active={loading} />
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="hidden md:table-header-group">
            <tr className="border-b border-gray-200 text-[11px] uppercase tracking-wider text-gray-500 dark:border-dark-border dark:text-gray-400">
              <th className="px-5 py-2.5 font-semibold">
                {t('settings.groups.name', 'Name')}
              </th>
              <th className="px-5 py-2.5 font-semibold">
                {t('settings.groups.description_field', 'Description')}
              </th>
              <th className="px-5 py-2.5 font-semibold">
                {t('settings.groups.members', 'Members')}
              </th>
              <th className="px-5 py-2.5 text-right font-semibold">
                {t('settings.groups.actions', 'Actions')}
              </th>
            </tr>
          </thead>

          <tbody className="divide-y divide-gray-100 dark:divide-dark-border">
            {!loading && groups.length === 0 && !showAddGroup && (
              <tr>
                <td colSpan={4} className="px-5 py-8 text-center">
                  <p className="text-sm text-gray-500 dark:text-gray-400">
                    {t('settings.groups.no_groups', 'No groups')}
                  </p>
                </td>
              </tr>
            )}
            {groups.map(group => (
              <GroupRow
                key={group.id}
                group={group}
                users={users}
                refetchGroups={refetch}
              />
            ))}
            {showAddGroup && (
              <tr className="flex flex-col gap-2 bg-blue-50/40 py-3 md:table-row md:py-0 dark:bg-blue-500/5">
                <td className={cellClass}>
                  <TextField
                    label={t('settings.groups.name', 'Name')}
                    value={newName}
                    onChange={event => setNewName(event.target.value)}
                    wrapperClassName="w-full"
                    fullWidth
                  />
                </td>
                <td className={cellClass}>
                  <TextField
                    label={t(
                      'settings.groups.description_field',
                      'Description'
                    )}
                    value={newDescription}
                    onChange={event => setNewDescription(event.target.value)}
                    wrapperClassName="w-full"
                    fullWidth
                  />
                </td>
                <td className={cellClass}>—</td>
                <td className={`${cellClass} text-right`}>
                  <div className="flex flex-col items-end gap-1">
                    <div className="flex flex-wrap justify-end gap-2">
                      <SettingsButton
                        size="sm"
                        variant="ghost"
                        onClick={closeAdd}
                      >
                        {t('general.action.cancel', 'Cancel')}
                      </SettingsButton>
                      <SettingsButton
                        size="sm"
                        variant="primary"
                        disabled={creating}
                        onClick={() => {
                          void submitAdd()
                        }}
                      >
                        {t('settings.groups.create', 'Create group')}
                      </SettingsButton>
                    </div>
                    {addError && (
                      <div
                        role="alert"
                        className="text-xs text-red-600 dark:text-red-400"
                      >
                        {addError}
                      </div>
                    )}
                  </div>
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </SettingsPanel>
  )
}

export default GroupsTable
