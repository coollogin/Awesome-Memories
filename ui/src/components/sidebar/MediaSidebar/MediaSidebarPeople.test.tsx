import React from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import { MemoryRouter } from 'react-router-dom'
import MediaSidebarPeople from './MediaSidebarPeople'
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
  },
}

const media: MediaSidebarMedia = {
  __typename: 'Media',
  id: '100',
  title: 'photo.jpg',
  type: MediaType.Photo,
  faces: [namedFace, unlabeledFace],
}

const renderPeople = () =>
  render(
    <MockedProvider mocks={[]} addTypename={false}>
      <MemoryRouter>
        <MediaSidebarPeople media={media} />
      </MemoryRouter>
    </MockedProvider>
  )

test('shows named and unlabeled people with management controls for admin', async () => {
  mockIsAdmin = true
  renderPeople()

  expect(screen.getByRole('button', { name: 'Alice' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Unlabeled' })).toBeInTheDocument()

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
