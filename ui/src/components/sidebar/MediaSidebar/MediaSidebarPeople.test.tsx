import React from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import { MemoryRouter } from 'react-router-dom'
import MediaSidebarPeople from './MediaSidebarPeople'
import { SET_FACE_GROUP_AVATAR_MUTATION } from './MediaSidebarPeople'
import { MediaType } from '../../../__generated__/globalTypes'
import { sidebarMediaQuery_media_faces } from './__generated__/sidebarMediaQuery'
import { MediaSidebarMedia } from './MediaSidebar'

let mockIsAdmin = true

vi.mock('../../../components/routes/AuthorizedRoute', () => ({
  useIsAdmin: () => mockIsAdmin,
  Authorized: ({ children }: { children: React.ReactNode }) => children,
}))

beforeEach(() => {
  mockIsAdmin = true
})

const namedFace: sidebarMediaQuery_media_faces = {
  __typename: 'ImageFace',
  id: '1',
  rectangle: {
    __typename: 'FaceRectangle',
    minX: 0.1,
    maxX: 0.5,
    minY: 0.1,
    maxY: 0.5,
  },
  faceGroup: {
    __typename: 'FaceGroup',
    id: '10',
    label: 'Alice',
    imageFaceCount: 2,
    avatarImageFace: null,
  },
  media: {
    __typename: 'Media',
    id: '100',
    title: 'photo.jpg',
    thumbnail: {
      __typename: 'MediaURL',
      url: '/photo/thumb.jpg',
      width: 100,
      height: 100,
    },
  },
}

const unlabeledFace: sidebarMediaQuery_media_faces = {
  ...namedFace,
  id: '2',
  faceGroup: {
    __typename: 'FaceGroup',
    id: '20',
    label: null,
    imageFaceCount: 1,
    avatarImageFace: null,
  },
}

const media: MediaSidebarMedia = {
  __typename: 'Media',
  id: '100',
  title: 'photo.jpg',
  type: MediaType.Photo,
  faces: [namedFace, unlabeledFace],
}

const renderPeople = (
  testMedia: MediaSidebarMedia = media,
  mocks: React.ComponentProps<typeof MockedProvider>['mocks'] = []
) =>
  render(
    <MockedProvider mocks={mocks} addTypename={false}>
      <MemoryRouter>
        <MediaSidebarPeople media={testMedia} />
      </MemoryRouter>
    </MockedProvider>
  )

const mediaWithCurrentAvatar: MediaSidebarMedia = {
  ...media,
  faces: [
    {
      ...namedFace,
      faceGroup: {
        ...namedFace.faceGroup,
        avatarImageFace: {
          __typename: 'ImageFace',
          id: namedFace.id,
        },
      },
    },
  ],
}

test('shows named and unlabeled people with management controls for admin', async () => {
  mockIsAdmin = true
  renderPeople()

  expect(screen.getByRole('button', { name: 'Alice' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Unlabeled' })).toBeInTheDocument()
  expect(screen.getAllByRole('button', { name: 'Set as avatar' })).toHaveLength(
    1
  )

  const menuButton = screen
    .getAllByRole('button')
    .find(button => button.textContent === '')
  expect(menuButton).toBeDefined()

  fireEvent.click(menuButton!)
  expect(await screen.findByText('Change label')).toBeInTheDocument()
  expect(screen.getByText('Merge face')).toBeInTheDocument()
  expect(screen.getByText('Detach image')).toBeInTheDocument()
  expect(screen.getByText('Move face')).toBeInTheDocument()
})

test('shows only named people without management controls for non-admin', () => {
  mockIsAdmin = false
  renderPeople()

  expect(screen.getByText('Alice')).toBeInTheDocument()
  expect(screen.queryByText('Unlabeled')).not.toBeInTheDocument()
  expect(screen.queryAllByRole('button')).toHaveLength(0)
  expect(
    screen
      .getAllByRole('link')
      .some(x => x.getAttribute('href') == '/people/10')
  ).toBeTruthy()
  expect(
    screen
      .queryAllByRole('link')
      .some(x => x.getAttribute('href') == '/people/20')
  ).toBeFalsy()

  fireEvent.click(screen.getByText('Alice'))
  expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
})

test('sets the selected named face as the person avatar', async () => {
  mockIsAdmin = true
  const setAvatarMutation = {
    request: {
      query: SET_FACE_GROUP_AVATAR_MUTATION,
      variables: {
        faceGroupID: namedFace.faceGroup.id,
        imageFaceID: namedFace.id,
      },
    },
    result: {
      data: {
        setFaceGroupAvatar: {
          __typename: 'FaceGroup',
          id: namedFace.faceGroup.id,
          avatarImageFace: {
            __typename: 'ImageFace',
            id: namedFace.id,
          },
        },
      },
    },
  }

  renderPeople(media, [setAvatarMutation])

  fireEvent.click(screen.getByRole('button', { name: 'Set as avatar' }))

  expect(await screen.findByRole('status')).toHaveTextContent('Avatar updated')
  expect(screen.getByRole('button', { name: 'Current avatar' })).toBeDisabled()
  expect(
    screen.queryByRole('button', { name: 'Set as avatar' })
  ).not.toBeInTheDocument()
})

test('shows the current avatar and disables selecting it again', () => {
  mockIsAdmin = true
  renderPeople(mediaWithCurrentAvatar)

  expect(screen.getByRole('button', { name: 'Current avatar' })).toBeDisabled()
  expect(
    screen.queryByRole('button', { name: 'Set as avatar' })
  ).not.toBeInTheDocument()
})

test('shows an error when updating the avatar fails', async () => {
  mockIsAdmin = true
  const setAvatarMutation = {
    request: {
      query: SET_FACE_GROUP_AVATAR_MUTATION,
      variables: {
        faceGroupID: namedFace.faceGroup.id,
        imageFaceID: namedFace.id,
      },
    },
    error: new Error('boom'),
  }

  renderPeople(media, [setAvatarMutation])

  fireEvent.click(screen.getByRole('button', { name: 'Set as avatar' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Could not update avatar. Please try again.'
  )
  expect(screen.getByRole('button', { name: 'Set as avatar' })).toBeEnabled()
})

test('does not offer avatar selection for unlabeled people', () => {
  mockIsAdmin = true
  const unlabeledMedia: MediaSidebarMedia = {
    ...media,
    faces: [unlabeledFace],
  }

  renderPeople(unlabeledMedia)

  expect(screen.getByText('Unlabeled')).toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Set as avatar' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Current avatar' })
  ).not.toBeInTheDocument()
})
