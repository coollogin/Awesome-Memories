import { gql, useMutation } from '@apollo/client'
import React, { useState } from 'react'
import { useTranslation } from 'react-i18next'
import Checkbox from '../../../primitives/form/Checkbox'
import { TextField } from '../../../primitives/form/Input'
import { createUser, createUserVariables } from './__generated__/createUser'
import {
  userAddRootPath,
  userAddRootPathVariables,
} from './__generated__/userAddRootPath'
import { SettingsButton } from '../SettingsPanel'

export const CREATE_USER_MUTATION = gql`
  mutation createUser($username: String!, $admin: Boolean!) {
    createUser(username: $username, admin: $admin) {
      id
      username
      admin
      __typename
    }
  }
`

export const USER_ADD_ROOT_PATH_MUTATION = gql`
  mutation userAddRootPath($id: ID!, $rootPath: String!) {
    userAddRootPath(id: $id, rootPath: $rootPath) {
      id
    }
  }
`

const initialState = {
  username: '',
  rootPath: '',
  admin: false,
  userAdded: false,
}

type AddUserRowProps = {
  setShow: React.Dispatch<React.SetStateAction<boolean>>
  show: boolean
  onUserAdded(): void
}

const cellClass = 'block px-5 py-2.5 md:table-cell md:px-5 md:py-3 md:align-top'

const AddUserRow = ({ setShow, show, onUserAdded }: AddUserRowProps) => {
  const { t } = useTranslation()
  const [state, setState] = useState(initialState)

  const finished = () => {
    setState(initialState)
    onUserAdded()
  }

  const [addRootPath, { loading: addRootPathLoading }] = useMutation<
    userAddRootPath,
    userAddRootPathVariables
  >(USER_ADD_ROOT_PATH_MUTATION, {
    onCompleted: () => {
      finished()
    },
    onError: () => {
      finished()
    },
  })

  const [createUser, { loading: createUserLoading }] = useMutation<
    createUser,
    createUserVariables
  >(CREATE_USER_MUTATION, {
    onCompleted: ({ createUser: { id } }) => {
      if (state.rootPath) {
        addRootPath({
          variables: {
            id: id,
            rootPath: state.rootPath,
          },
        })
      } else {
        finished()
      }
    },
  })

  const loading = addRootPathLoading || createUserLoading

  function updateInput(
    event: React.ChangeEvent<HTMLInputElement>,
    key: string
  ) {
    setState({
      ...state,
      [key]: event.target.value,
    })
  }

  if (!show) {
    return null
  }

  return (
    <tr className="flex flex-col gap-2 bg-blue-50/40 py-3 md:table-row md:py-0 dark:bg-blue-500/5">
      <td className={cellClass}>
        <TextField
          className="w-full"
          placeholder={t('login_page.field.username', 'Username')}
          value={state.username}
          onChange={e => updateInput(e, 'username')}
        />
      </td>
      <td className={cellClass}>
        <TextField
          className="w-full"
          placeholder={t(
            'login_page.initial_setup.field.photo_path.placeholder',
            '/path/to/photos'
          )}
          value={state.rootPath}
          onChange={e => updateInput(e, 'rootPath')}
        />
      </td>
      <td className={cellClass}>
        <Checkbox
          label="Admin"
          checked={state.admin}
          onChange={e => {
            setState({
              ...state,
              admin: e.target.checked || false,
            })
          }}
        />
      </td>
      <td className={`${cellClass} text-right`}>
        <div className="flex justify-end gap-2">
          <SettingsButton
            size="sm"
            variant="ghost"
            onClick={() => setShow(false)}
          >
            {t('general.action.cancel', 'Cancel')}
          </SettingsButton>
          <SettingsButton
            size="sm"
            type="submit"
            variant="primary"
            disabled={loading}
            onClick={() => {
              createUser({
                variables: {
                  username: state.username,
                  admin: state.admin,
                },
              })
            }}
          >
            {t('settings.users.add_user.submit', 'Add user')}
          </SettingsButton>
        </div>
      </td>
    </tr>
  )
}

export default AddUserRow
