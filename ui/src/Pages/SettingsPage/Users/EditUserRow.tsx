import React from 'react'
import { useTranslation } from 'react-i18next'
import { EditRootPaths } from './EditUserRowRootPaths'
import { UserRowChildProps } from './UserRow'
import { TextField } from '../../../primitives/form/Input'
import Checkbox from '../../../primitives/form/Checkbox'
import { SettingsButton } from '../SettingsPanel'

const cellClass = 'block px-5 py-2.5 md:table-cell md:px-5 md:py-3 md:align-top'

const EditUserRow = ({
  user,
  state,
  setState,
  updateUser,
  updateUserLoading,
}: UserRowChildProps) => {
  const { t } = useTranslation()

  function updateInput(
    event: React.ChangeEvent<HTMLInputElement>,
    key: string
  ) {
    setState(state => ({
      ...state,
      [key]: event.target.value,
    }))
  }

  return (
    <tr className="flex flex-col gap-2 bg-blue-50/40 py-3 md:table-row md:py-0 dark:bg-blue-500/5">
      <td className={cellClass}>
        <TextField
          className="w-full"
          placeholder={user.username}
          value={state.username}
          onChange={e => updateInput(e, 'username')}
        />
      </td>
      <td className={cellClass}>
        <EditRootPaths user={user} />
      </td>
      <td className={cellClass}>
        <Checkbox
          label="Admin"
          checked={state.admin}
          onChange={e => {
            setState(state => ({
              ...state,
              admin: e.target.checked || false,
            }))
          }}
        />
      </td>
      <td className={`${cellClass} text-right`}>
        <div className="flex justify-end gap-2">
          <SettingsButton
            size="sm"
            variant="ghost"
            onClick={() =>
              setState(state => ({
                ...state,
                ...state.oldState,
              }))
            }
          >
            {t('general.action.cancel', 'Cancel')}
          </SettingsButton>
          <SettingsButton
            size="sm"
            variant="primary"
            disabled={updateUserLoading}
            onClick={() =>
              updateUser({
                variables: {
                  id: user.id,
                  username: state.username,
                  admin: state.admin,
                },
              })
            }
          >
            {t('general.action.save', 'Save')}
          </SettingsButton>
        </div>
      </td>
    </tr>
  )
}

export default EditUserRow
