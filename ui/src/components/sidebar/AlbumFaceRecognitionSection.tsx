import React, { useMemo, useState } from 'react'
import { gql, useMutation, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import Dropdown from '../../primitives/form/Dropdown'
import MessageBox from '../../primitives/form/MessageBox'

export type FaceRecognitionMode = 'inherit' | 'enabled' | 'disabled'

export interface AlbumFaceRecognitionAlbum {
  id: string
  faceRecognitionMode: FaceRecognitionMode
  effectiveFaceRecognitionMode: FaceRecognitionMode
  faceRecognitionSourceAlbum: {
    id: string
    title: string
  } | null
}

export interface AlbumFaceRecognitionQueryData {
  album: AlbumFaceRecognitionAlbum
}

export interface AlbumFaceRecognitionQueryVariables {
  id: string
}

export interface SetAlbumFaceRecognitionModeMutationData {
  setAlbumFaceRecognitionMode: AlbumFaceRecognitionAlbum
}

export interface SetAlbumFaceRecognitionModeMutationVariables {
  albumId: string
  mode: FaceRecognitionMode
}

const ALBUM_FACE_RECOGNITION_FIELDS = `
  id
  faceRecognitionMode
  effectiveFaceRecognitionMode
  faceRecognitionSourceAlbum {
    id
    title
  }
`

export const ALBUM_FACE_RECOGNITION_QUERY = gql`
  query albumFaceRecognitionQuery($id: ID!) {
    album(id: $id) {
      ${ALBUM_FACE_RECOGNITION_FIELDS}
    }
  }
`

export const SET_ALBUM_FACE_RECOGNITION_MODE_MUTATION = gql`
  mutation setAlbumFaceRecognitionModeMutation(
    $albumId: ID!
    $mode: FaceRecognitionMode!
  ) {
    setAlbumFaceRecognitionMode(albumId: $albumId, mode: $mode) {
      ${ALBUM_FACE_RECOGNITION_FIELDS}
    }
  }
`

type AlbumFaceRecognitionSectionProps = {
  albumId: string
}

const isFaceRecognitionMode = (value: string): value is FaceRecognitionMode =>
  value === 'inherit' || value === 'enabled' || value === 'disabled'

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const AlbumFaceRecognitionSection = ({
  albumId,
}: AlbumFaceRecognitionSectionProps) => {
  const { t } = useTranslation()
  const [actionError, setActionError] = useState<string | null>(null)

  const { data, loading, error } = useQuery<
    AlbumFaceRecognitionQueryData,
    AlbumFaceRecognitionQueryVariables
  >(ALBUM_FACE_RECOGNITION_QUERY, { variables: { id: albumId } })

  const [setMode, { loading: saving }] = useMutation<
    SetAlbumFaceRecognitionModeMutationData,
    SetAlbumFaceRecognitionModeMutationVariables
  >(SET_ALBUM_FACE_RECOGNITION_MODE_MUTATION, {
    update(cache, { data }) {
      if (!data?.setAlbumFaceRecognitionMode) return
      cache.writeQuery({
        query: ALBUM_FACE_RECOGNITION_QUERY,
        variables: { id: albumId },
        data: { album: data.setAlbumFaceRecognitionMode },
      })
    },
  })

  const items = useMemo(
    () => [
      {
        value: 'inherit',
        label: t('album_face_recognition.modes.inherit', 'Inherit from parent'),
      },
      {
        value: 'enabled',
        label: t('album_face_recognition.modes.enabled', 'Enabled'),
      },
      {
        value: 'disabled',
        label: t('album_face_recognition.modes.disabled', 'Disabled'),
      },
    ],
    [t]
  )

  const album = data?.album
  const mode = album?.faceRecognitionMode ?? 'inherit'
  const effectiveMode = album?.effectiveFaceRecognitionMode
  const sourceAlbum = album?.faceRecognitionSourceAlbum

  let statusText: string | null = null
  if (album) {
    if (effectiveMode === 'disabled' && !sourceAlbum) {
      statusText = t(
        'album_face_recognition.status.global_disabled',
        'Face recognition is disabled on this server.'
      )
    } else if (mode === 'inherit') {
      if (sourceAlbum) {
        statusText =
          effectiveMode === 'disabled'
            ? t(
                'album_face_recognition.status.inherited_disabled',
                'Disabled by "{{album}}".',
                { album: sourceAlbum.title }
              )
            : t(
                'album_face_recognition.status.inherited_enabled',
                'Enabled by "{{album}}".',
                { album: sourceAlbum.title }
              )
      } else {
        statusText = t(
          'album_face_recognition.status.default_enabled',
          'Enabled by default.'
        )
      }
    } else if (mode === 'enabled') {
      statusText = t(
        'album_face_recognition.status.configured_enabled',
        'Enabled on this album.'
      )
    } else {
      statusText = t(
        'album_face_recognition.status.configured_disabled',
        'Disabled on this album.'
      )
    }
  }

  const handleChange = async (value: string) => {
    if (!isFaceRecognitionMode(value) || value === mode) return
    setActionError(null)
    try {
      await setMode({ variables: { albumId, mode: value } })
    } catch (err) {
      setActionError(errorMessage(err))
    }
  }

  return (
    <div>
      <label
        className="block mb-2 text-sm"
        htmlFor="album-face-recognition-mode"
      >
        {t('album_face_recognition.mode_label', 'Face recognition')}
      </label>
      {loading && <div>{t('general.loading.default', 'Loading...')}</div>}
      {error && (
        <MessageBox
          show
          type="negative"
          message={
            errorMessage(error) ||
            t(
              'album_face_recognition.load_error',
              'Could not load face recognition settings'
            )
          }
        />
      )}
      {!loading && !error && album && (
        <>
          <Dropdown
            id="album-face-recognition-mode"
            aria-label={t(
              'album_face_recognition.mode_label',
              'Face recognition'
            )}
            items={items}
            selected={mode}
            setSelected={value => void handleChange(value)}
            disabled={saving}
          />
          {statusText && (
            <p className="mt-2 text-sm text-gray-600 dark:text-gray-300">
              {statusText}
            </p>
          )}
        </>
      )}
      <MessageBox show={!!actionError} type="negative" message={actionError} />
    </div>
  )
}

export default AlbumFaceRecognitionSection
