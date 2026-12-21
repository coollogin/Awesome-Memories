import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { GraphQLError } from 'graphql'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import AlbumFaceRecognitionSection, {
  ALBUM_FACE_RECOGNITION_QUERY,
  AlbumFaceRecognitionAlbum,
  FaceRecognitionMode,
  SET_ALBUM_FACE_RECOGNITION_MODE_MUTATION,
} from './AlbumFaceRecognitionSection'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string,
      options?: Record<string, string | number>
    ) => {
      let text = fallback ?? key
      if (options) {
        for (const [optionKey, optionValue] of Object.entries(options)) {
          text = text.replace(`{{${optionKey}}}`, String(optionValue))
        }
      }
      return text
    },
    i18n: { language: 'en' },
  }),
}))

const ALBUM_ID = '42'

const makeAlbum = (
  mode: FaceRecognitionMode,
  effectiveMode: FaceRecognitionMode,
  source: { id: string; title: string } | null = null
): AlbumFaceRecognitionAlbum => ({
  id: ALBUM_ID,
  faceRecognitionMode: mode,
  effectiveFaceRecognitionMode: effectiveMode,
  faceRecognitionSourceAlbum: source,
})

const queryMock = (album: AlbumFaceRecognitionAlbum) => ({
  request: {
    query: ALBUM_FACE_RECOGNITION_QUERY,
    variables: { id: ALBUM_ID },
  },
  result: {
    data: { album },
  },
})

const renderSection = (
  mocks: React.ComponentProps<typeof MockedProvider>['mocks']
) =>
  render(
    <MockedProvider addTypename={false} mocks={mocks}>
      <AlbumFaceRecognitionSection albumId={ALBUM_ID} />
    </MockedProvider>
  )

describe('AlbumFaceRecognitionSection', () => {
  test('shows configured mode and saves a new mode', async () => {
    const updated = makeAlbum('disabled', 'disabled', {
      id: ALBUM_ID,
      title: 'Family',
    })
    renderSection([
      queryMock(makeAlbum('inherit', 'enabled')),
      {
        request: {
          query: SET_ALBUM_FACE_RECOGNITION_MODE_MUTATION,
          variables: { albumId: ALBUM_ID, mode: 'disabled' },
        },
        result: { data: { setAlbumFaceRecognitionMode: updated } },
      },
    ])

    const select = await screen.findByLabelText('Face recognition')
    expect(select).toHaveValue('inherit')
    expect(screen.getByText('Enabled by default.')).toBeInTheDocument()

    fireEvent.change(select, { target: { value: 'disabled' } })

    await waitFor(() => expect(select).toHaveValue('disabled'))
    expect(screen.getByText('Disabled on this album.')).toBeInTheDocument()
  })

  test('shows inherited status from a parent album', async () => {
    renderSection([
      queryMock(
        makeAlbum('inherit', 'disabled', {
          id: '7',
          title: 'Imported photos',
        })
      ),
    ])

    expect(
      await screen.findByText('Disabled by "Imported photos".')
    ).toBeInTheDocument()
  })

  test('shows global disabled status when server face recognition is off', async () => {
    renderSection([queryMock(makeAlbum('enabled', 'disabled', null))])

    expect(
      await screen.findByText('Face recognition is disabled on this server.')
    ).toBeInTheDocument()
  })

  test('shows an error when saving fails', async () => {
    renderSection([
      queryMock(makeAlbum('inherit', 'enabled')),
      {
        request: {
          query: SET_ALBUM_FACE_RECOGNITION_MODE_MUTATION,
          variables: { albumId: ALBUM_ID, mode: 'enabled' },
        },
        result: {
          errors: [new GraphQLError('forbidden')],
        },
      },
    ])

    const select = await screen.findByLabelText('Face recognition')
    fireEvent.change(select, { target: { value: 'enabled' } })

    expect(await screen.findByText('forbidden')).toBeInTheDocument()
  })
})
