import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import FaceGroupTitle from './FaceGroupTitle'
import { SET_GROUP_HIDDEN_MUTATION } from '../PeoplePage'
import { singleFaceGroup_faceGroup } from './__generated__/singleFaceGroup'
import { settingsButtonClass } from '../../SettingsPage/SettingsPanel'

const faceGroup: singleFaceGroup_faceGroup = {
  __typename: 'FaceGroup',
  id: '5',
  label: null,
  hidden: false,
  imageFaces: [],
}

let mockIsAdmin = true

vi.mock('../../../components/routes/AuthorizedRoute', () => ({
  useIsAdmin: () => mockIsAdmin,
  Authorized: ({ children }: { children: React.ReactNode }) => children,
}))

beforeEach(() => {
  mockIsAdmin = true
})

test('styles person actions with settings buttons', () => {
  render(
    <MockedProvider mocks={[]} addTypename={false}>
      <MemoryRouter>
        <FaceGroupTitle faceGroup={faceGroup} />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.getByRole('button', { name: 'Change label' })).toHaveClass(
    ...settingsButtonClass('ghost', 'md').split(' ')
  )
  expect(screen.getByRole('button', { name: 'Merge face' })).toHaveClass(
    ...settingsButtonClass('ghost', 'md').split(' ')
  )
  expect(screen.getByRole('button', { name: 'Hide' })).toHaveClass(
    ...settingsButtonClass('ghost', 'md').split(' ')
  )
})

test('hides a face group from the single face group page', async () => {
  const hideMutation = {
    request: {
      query: SET_GROUP_HIDDEN_MUTATION,
      variables: { groupID: '5', hidden: true },
    },
    newData: vi.fn(() => ({
      data: {
        setFaceGroupHidden: {
          __typename: 'FaceGroup',
          id: '5',
          label: null,
          hidden: true,
        },
      },
    })),
  }

  const LocationProbe = () => {
    const location = useLocation()
    const state = location.state as { hiddenGroupID?: string } | null
    return (
      <div data-testid="location-probe">
        {location.pathname}|{state?.hiddenGroupID ?? ''}
      </div>
    )
  }

  render(
    <MockedProvider mocks={[hideMutation]} addTypename={false}>
      <MemoryRouter initialEntries={['/people/5']}>
        <Routes>
          <Route
            path="/people/5"
            element={<FaceGroupTitle faceGroup={faceGroup} />}
          />
          <Route path="/people" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.queryByRole('status')).not.toBeInTheDocument()

  fireEvent.click(screen.getByRole('button', { name: 'Hide' }))

  await waitFor(() => {
    expect(hideMutation.newData).toHaveBeenCalled()
    expect(screen.getByTestId('location-probe')).toHaveTextContent('/people|5')
  })
})

test('shows a hidden status on a hidden face group page', () => {
  render(
    <MockedProvider mocks={[]} addTypename={false}>
      <MemoryRouter>
        <FaceGroupTitle faceGroup={{ ...faceGroup, hidden: true }} />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.getByRole('status')).toHaveTextContent(
    'This person is hidden from People and face recognition. Use Restore to show them again.'
  )
})

test('restores a hidden face group from the single face group page', async () => {
  const restoreMutation = {
    request: {
      query: SET_GROUP_HIDDEN_MUTATION,
      variables: { groupID: '5', hidden: false },
    },
    newData: vi.fn(() => ({
      data: {
        setFaceGroupHidden: {
          __typename: 'FaceGroup',
          id: '5',
          label: null,
          hidden: false,
        },
      },
    })),
  }

  render(
    <MockedProvider mocks={[restoreMutation]} addTypename={false}>
      <MemoryRouter>
        <FaceGroupTitle faceGroup={{ ...faceGroup, hidden: true }} />
      </MemoryRouter>
    </MockedProvider>
  )

  fireEvent.click(screen.getByRole('button', { name: 'Restore' }))

  await waitFor(() => {
    expect(restoreMutation.newData).toHaveBeenCalled()
  })
})

test('hides management controls from non-admin users', () => {
  mockIsAdmin = false
  render(
    <MockedProvider mocks={[]} addTypename={false}>
      <MemoryRouter>
        <FaceGroupTitle faceGroup={{ ...faceGroup, label: 'Alice' }} />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.getByRole('heading', { name: 'Alice' })).toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Change label' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Merge face' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Detach images' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Move faces' })
  ).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Hide' })).not.toBeInTheDocument()
  expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
})

test('hides hidden notice and restore control from non-admin users', () => {
  mockIsAdmin = false
  render(
    <MockedProvider mocks={[]} addTypename={false}>
      <MemoryRouter>
        <FaceGroupTitle faceGroup={{ ...faceGroup, hidden: true }} />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.queryByRole('status')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Restore' })
  ).not.toBeInTheDocument()
})
