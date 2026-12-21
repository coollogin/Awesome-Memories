import React, { useState } from 'react'
import { gql, useMutation } from '@apollo/client'
import { USERS_QUERY } from './UsersTable'
import { useTranslation } from 'react-i18next'
import { USER_ADD_ROOT_PATH_MUTATION } from './AddUserRow'
import {
  userRemoveAlbumPathMutation,
  userRemoveAlbumPathMutationVariables,
} from './__generated__/userRemoveAlbumPathMutation'
import {
  settingsUsersQuery_user,
  settingsUsersQuery_user_rootAlbums,
} from './__generated__/settingsUsersQuery'
import { userAddRootPath } from './__generated__/userAddRootPath'
import { TextField } from '../../../primitives/form/Input'
import { SettingsButton } from '../SettingsPanel'
import ActionIcon from '../SettingsIcons'

const USER_REMOVE_ALBUM_PATH_MUTATION = gql`
  mutation userRemoveAlbumPathMutation($userId: ID!, $albumId: ID!) {
    userRemoveRootAlbum(userId: $userId, albumId: $albumId) {
      id
    }
  }
`

type EditRootPathProps = {
  album: settingsUsersQuery_user_rootAlbums
  user: settingsUsersQuery_user
}

const EditRootPath = ({ album, user }: EditRootPathProps) => {
  const { t } = useTranslation()
  const [removeAlbumPath, { loading }] = useMutation<
    userRemoveAlbumPathMutation,
    userRemoveAlbumPathMutationVariables
  >(USER_REMOVE_ALBUM_PATH_MUTATION, {
    refetchQueries: [
      {
        query: USERS_QUERY,
      },
    ],
  })

  return (
    <li className="flex items-center justify-between gap-2 rounded-md bg-gray-100 px-2 py-1 dark:bg-dark-bg">
      <span className="truncate font-mono text-xs">{album.filePath}</span>
      <button
        type="button"
        disabled={loading}
        onClick={() =>
          removeAlbumPath({
            variables: {
              userId: user.id,
              albumId: album.id,
            },
          })
        }
        className="flex-shrink-0 rounded p-1 text-red-600 outline-none hover:bg-red-50 focus-visible:ring-2 focus-visible:ring-red-300 disabled:opacity-50 dark:text-red-400 dark:hover:bg-red-500/10"
        aria-label={`${t('general.action.remove', 'Remove')}: ${
          album.filePath
        }`}
        title={t('general.action.remove', 'Remove')}
      >
        <ActionIcon name="trash" className="h-3.5 w-3.5" />
      </button>
    </li>
  )
}

type EditNewRootPathProps = {
  userID: string
}

const EditNewRootPath = ({ userID }: EditNewRootPathProps) => {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const [addRootPath, { loading }] = useMutation<userAddRootPath>(
    USER_ADD_ROOT_PATH_MUTATION,
    {
      refetchQueries: [
        {
          query: USERS_QUERY,
        },
      ],
    }
  )

  return (
    <li className="mt-2 flex gap-1">
      <TextField
        className="w-full"
        value={value}
        onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
          setValue(e.target.value)
        }
        disabled={loading}
      />
      <SettingsButton
        size="sm"
        variant="subtle"
        disabled={loading}
        onClick={() => {
          setValue('')
          addRootPath({
            variables: {
              id: userID,
              rootPath: value,
            },
          })
        }}
      >
        {t('general.action.add', 'Add')}
      </SettingsButton>
    </li>
  )
}

type EditRootPathsProps = {
  user: settingsUsersQuery_user
}

export const EditRootPaths = ({ user }: EditRootPathsProps) => {
  const editRows = user.rootAlbums.map(album => (
    <EditRootPath key={album.id} album={album} user={user} />
  ))

  return (
    <ul className="flex max-w-md flex-col gap-1">
      {editRows}
      <EditNewRootPath userID={user.id} />
    </ul>
  )
}
