import React from 'react'
import { Trans, useTranslation } from 'react-i18next'
import Checkbox from '../../../primitives/form/Checkbox'
import Modal from '../../../primitives/Modal'
import ChangePasswordModal from './UserChangePassword'
import { UserRowChildProps } from './UserRow'
import { SettingsIconButton } from '../SettingsPanel'
import ActionIcon from '../SettingsIcons'
import { userAvatarGradient, userInitial } from '../../../helpers/avatar'

const cellClass = 'block px-5 py-2.5 md:table-cell md:px-5 md:py-3 md:align-top'

const ViewUserRow = ({
  user,
  // state,
  setState,
  scanUser,
  deleteUser,
  setChangePassword,
  setConfirmDelete,
  scanUserCalled,
  showChangePassword,
  showConfirmDelete,
}: UserRowChildProps) => {
  const { t } = useTranslation()
  const paths = (
    <ul className="flex flex-wrap gap-1.5">
      {user.rootAlbums.map(album => (
        <li
          key={album.id}
          className="max-w-full truncate rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs text-gray-700 dark:bg-dark-bg dark:text-gray-300"
        >
          {album.filePath}
        </li>
      ))}
      {user.rootAlbums.length === 0 && (
        <li className="text-xs italic text-gray-400 dark:text-gray-500">
          {t('settings.users.table.row.no_paths', 'No photo paths')}
        </li>
      )}
    </ul>
  )

  return (
    <tr className="flex flex-col gap-2 py-3 md:table-row md:py-0">
      <td className={cellClass}>
        <div className="flex items-center gap-2.5">
          <span
            className={`flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full bg-gradient-to-br ${userAvatarGradient(
              user.username
            )} text-xs font-semibold uppercase text-white`}
            aria-hidden="true"
          >
            {userInitial(user.username)}
          </span>
          <span className="truncate font-semibold text-gray-900 dark:text-dark-text">
            {user.username}
          </span>
        </div>
      </td>
      <td className={cellClass}>{paths}</td>
      <td className={cellClass}>
        <Checkbox label="Admin" disabled checked={user.admin} />
      </td>
      <td className={`${cellClass} text-right`}>
        <div className="flex items-center justify-end gap-0.5">
          <SettingsIconButton
            aria-label={t('settings.users.table.row.action.edit', 'Edit')}
            title={t('settings.users.table.row.action.edit', 'Edit')}
            onClick={() => {
              setState(state => {
                const oldState = { ...state }
                delete oldState.oldState
                return { ...state, editing: true, oldState }
              })
            }}
          >
            <ActionIcon name="edit" />
          </SettingsIconButton>
          <SettingsIconButton
            aria-label={t('settings.users.table.row.action.scan', 'Scan')}
            title={t('settings.users.table.row.action.scan', 'Scan')}
            disabled={scanUserCalled}
            onClick={() => scanUser({ variables: { userId: user.id } })}
          >
            <ActionIcon name="scan" />
          </SettingsIconButton>
          <SettingsIconButton
            aria-label={t(
              'settings.users.table.row.action.change_password',
              'Change password'
            )}
            title={t(
              'settings.users.table.row.action.change_password',
              'Change password'
            )}
            onClick={() => setChangePassword(true)}
          >
            <ActionIcon name="key" />
          </SettingsIconButton>
          <ChangePasswordModal
            user={user}
            open={showChangePassword}
            onClose={() => setChangePassword(false)}
          />
          <SettingsIconButton
            danger
            aria-label={t('settings.users.table.row.action.delete', 'Delete')}
            title={t('settings.users.table.row.action.delete', 'Delete')}
            onClick={() => {
              setConfirmDelete(true)
            }}
          >
            <ActionIcon name="trash" />
          </SettingsIconButton>
          <Modal
            open={showConfirmDelete}
            onClose={() => setConfirmDelete(false)}
            title={t('settings.users.confirm_delete_user.title', 'Delete user')}
            actions={[
              {
                key: 'cancel',
                label: t('general.action.cancel', 'Cancel'),
                onClick: () => setConfirmDelete(false),
              },
              {
                key: 'delete',
                label: t(
                  'settings.users.confirm_delete_user.action',
                  'Delete {{user}}',
                  { user: user.username }
                ),
                onClick: () => {
                  setConfirmDelete(false)
                  deleteUser({
                    variables: {
                      id: user.id,
                    },
                  })
                },
                variant: 'negative',
              },
            ]}
            description={
              <Trans
                t={t}
                i18nKey="settings.users.confirm_delete_user.description"
              >
                <p>
                  {`Are you sure, you want to delete `}
                  <b>{user.username}</b>?
                </p>
                <p>{`This action cannot be undone`}</p>
              </Trans>
            }
          />
        </div>
      </td>
    </tr>
  )
}

export default ViewUserRow
