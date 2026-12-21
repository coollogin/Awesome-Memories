import React from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { PersonPage } from './PeoplePage'
import { SINGLE_FACE_GROUP } from './SingleFaceGroup/SingleFaceGroup'
import { settingsButtonClass } from '../SettingsPage/SettingsPanel'

vi.mock('../../components/routes/AuthorizedRoute', () => ({
  useIsAdmin: () => true,
  Authorized: ({ children }: { children: React.ReactNode }) => children,
}))

vi.mock('../../hooks/useScrollPagination')

test('person page has a settings-styled Back button to the people list', async () => {
  const graphqlMocks = [
    {
      request: {
        query: SINGLE_FACE_GROUP,
        variables: { limit: 200, offset: 0, id: '123' },
      },
      result: {
        data: {
          faceGroup: {
            __typename: 'FaceGroup',
            id: '123',
            label: 'Alice',
            hidden: false,
            imageFaces: [],
          },
        },
      },
    },
  ]

  render(
    <MemoryRouter initialEntries={['/people/123']}>
      <MockedProvider mocks={graphqlMocks} addTypename={false}>
        <Routes>
          <Route path="/people/:person" element={<PersonPage />} />
          <Route path="/people" element={<div>People list</div>} />
        </Routes>
      </MockedProvider>
    </MemoryRouter>
  )

  const backButton = screen.getByRole('button', { name: /Back/i })
  expect(backButton).toHaveClass(
    ...settingsButtonClass('ghost', 'md').split(' ')
  )
  expect(backButton.querySelector('svg')).toBeInTheDocument()

  fireEvent.click(backButton)

  expect(await screen.findByText('People list')).toBeInTheDocument()
})
