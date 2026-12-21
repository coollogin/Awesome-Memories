import React, { useState } from 'react'
import { useQuery, gql } from '@apollo/client'
import UserRow from './UserRow'
import AddUserRow from './AddUserRow'
import { useTranslation } from 'react-i18next'
import { settingsUsersQuery } from './__generated__/settingsUsersQuery'
import Loader from '../../../primitives/Loader'
import SettingsPanel, { SettingsButton } from '../SettingsPanel'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'
import ActionIcon from '../SettingsIcons'

export const USERS_QUERY = gql`
  query settingsUsersQuery {
    user {
      id
      username
      admin
      rootAlbums {
        id
        filePath
      }
    }
  }
`

const UsersTable = () => {
  const { t } = useTranslation()
  const [showAddUser, setShowAddUser] = useState(false)

  const { loading, error, data, refetch } =
    useQuery<settingsUsersQuery>(USERS_QUERY)

  const title = t('settings.users.title', 'Users')
  const description = t(
    'settings.users.description',
    'User accounts, root folders and administrator permissions.'
  )

  if (error) {
    return (
      <SettingsPanel
        id="users"
        tone="blue"
        icon={<SettingsSectionIcon name="users" className="h-5 w-5" />}
        title={title}
        description={description}
      >
        <p role="alert" className="text-sm text-red-600 dark:text-red-400">
          {`${t('settings.users.load_error', 'Could not load users')}: ${
            error.message
          }`}
        </p>
      </SettingsPanel>
    )
  }

  let userRows: JSX.Element[] = []
  if (data?.user) {
    userRows = data.user.map(user => (
      <UserRow user={user} refetchUsers={refetch} key={user.id} />
    ))
  }

  return (
    <SettingsPanel
      id="users"
      tone="blue"
      icon={<SettingsSectionIcon name="users" className="h-5 w-5" />}
      title={title}
      description={description}
      action={
        <SettingsButton
          variant="primary"
          size="sm"
          disabled={showAddUser}
          onClick={() => setShowAddUser(true)}
        >
          <ActionIcon name="plus" className="h-3.5 w-3.5" />
          {t('settings.users.table.new_user', 'New user')}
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
                {t('settings.users.table.column_names.username', 'Username')}
              </th>
              <th className="px-5 py-2.5 font-semibold">
                {t(
                  'settings.users.table.column_names.photo_path',
                  'Photo path'
                )}
              </th>
              <th className="px-5 py-2.5 font-semibold">
                {t(
                  'settings.users.table.column_names.capabilities',
                  'Capabilities'
                )}
              </th>
              <th className="px-5 py-2.5 text-right font-semibold">
                {t('settings.users.table.column_names.action', 'Action')}
              </th>
            </tr>
          </thead>

          <tbody className="divide-y divide-gray-100 dark:divide-dark-border">
            {userRows}
            <AddUserRow
              show={showAddUser}
              setShow={setShowAddUser}
              onUserAdded={() => {
                setShowAddUser(false)
                refetch()
              }}
            />
          </tbody>
        </table>
      </div>
    </SettingsPanel>
  )
}

export default UsersTable
