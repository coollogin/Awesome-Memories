import React, { useState, useEffect } from 'react'
import { useMutation, gql } from '@apollo/client'
import { useTranslation } from 'react-i18next'

import { SidebarSection } from './SidebarComponents'
import { SettingsButton } from '../../Pages/SettingsPage/SettingsPanel'

import {
  setAlbumCover,
  setAlbumCoverVariables,
} from './__generated__/setAlbumCover'
import {
  resetAlbumCover,
  resetAlbumCoverVariables,
} from './__generated__/resetAlbumCover'
import { authToken } from '../../helpers/authentication'
import { useIsAdmin } from '../routes/AuthorizedRoute'

const RESET_ALBUM_COVER_MUTATION = gql`
  mutation resetAlbumCover($albumID: ID!) {
    resetAlbumCover(albumID: $albumID) {
      id
      thumbnail {
        id
        thumbnail {
          url
        }
      }
    }
  }
`
const SET_ALBUM_COVER_MUTATION = gql`
  mutation setAlbumCover($coverID: ID!) {
    setAlbumCover(coverID: $coverID) {
      id
      thumbnail {
        id
        thumbnail {
          url
        }
      }
    }
  }
`

type SidebarPhotoCoverProps = {
  cover_id: string
}

export const SidebarPhotoCover = ({ cover_id }: SidebarPhotoCoverProps) => {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()

  const [setAlbumCover] = useMutation<setAlbumCover, setAlbumCoverVariables>(
    SET_ALBUM_COVER_MUTATION,
    {
      variables: {
        coverID: cover_id,
      },
    }
  )

  const [buttonDisabled, setButtonDisabled] = useState(false)

  useEffect(() => {
    setButtonDisabled(false)
  }, [cover_id])

  if (!authToken() || !isAdmin) {
    return null
  }

  return (
    <SidebarSection
      id="sidebar-media-cover"
      title={t('sidebar.album.album_cover', 'Album cover')}
      icon="cover"
      tone="amber"
    >
      <SettingsButton
        type="button"
        variant="primary"
        size="sm"
        disabled={buttonDisabled}
        onClick={() => {
          setButtonDisabled(true)
          setAlbumCover({
            variables: {
              coverID: cover_id,
            },
          })
        }}
      >
        {t('sidebar.album.set_cover', 'Set as album cover photo')}
      </SettingsButton>
    </SidebarSection>
  )
}

type SidebarAlbumCoverProps = {
  id: string
}

export const SidebarAlbumCover = ({ id }: SidebarAlbumCoverProps) => {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()

  const [resetAlbumCover] = useMutation<
    resetAlbumCover,
    resetAlbumCoverVariables
  >(RESET_ALBUM_COVER_MUTATION, {
    variables: {
      albumID: id,
    },
  })

  const [buttonDisabled, setButtonDisabled] = useState(false)

  useEffect(() => {
    setButtonDisabled(false)
  }, [id])

  if (!isAdmin) {
    return null
  }

  return (
    <SidebarSection
      id="sidebar-album-cover"
      title={t('sidebar.album.album_cover', 'Album cover')}
      icon="cover"
      tone="amber"
    >
      <SettingsButton
        type="button"
        variant="danger"
        size="sm"
        disabled={buttonDisabled}
        onClick={() => {
          setButtonDisabled(true)
          resetAlbumCover({
            variables: {
              albumID: id,
            },
          })
        }}
      >
        {t('sidebar.album.reset_cover', 'Reset cover photo')}
      </SettingsButton>
    </SidebarSection>
  )
}
