import React from 'react'
import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen } from '@testing-library/react'

import * as authentication from '../../helpers/authentication'
import { ADMIN_QUERY } from './Layout'
import { MemoryRouter } from 'react-router-dom'
import MainMenu, { CURRENT_USER_QUERY, MAPBOX_QUERY } from './MainMenu'

vi.mock('../../helpers/authentication.ts')

const authTokenMock = vi.mocked(authentication.authToken)

afterEach(() => {
  authTokenMock.mockClear()
})

test('Layout sidebar component', async () => {
  authTokenMock.mockImplementation(() => 'test-token')

  const mockedGraphql = [
    {
      request: {
        query: ADMIN_QUERY,
      },
      result: {
        data: {
          myUser: {
            admin: true,
          },
        },
      },
    },
    {
      request: {
        query: MAPBOX_QUERY,
      },
      result: {
        data: {
          mapboxToken: true,
        },
      },
    },
    {
      request: {
        query: CURRENT_USER_QUERY,
      },
      result: {
        data: {
          myUser: {
            id: '1',
            username: 'admin',
          },
        },
      },
    },
  ]

  render(
    <MockedProvider mocks={mockedGraphql} addTypename={false}>
      <MemoryRouter>
        <MainMenu />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(screen.getByText('Timeline')).toBeInTheDocument()
  expect(screen.getByText('Albums')).toBeInTheDocument()

  const albumsLink = screen.getByText('Albums').closest('a')
  const timelineLink = screen.getByText('Timeline').closest('a')
  expect(albumsLink).not.toBeNull()
  expect(timelineLink).not.toBeNull()
  expect(
    albumsLink!.compareDocumentPosition(timelineLink!) &
      Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy()

  expect(await screen.findByText('Settings')).toBeInTheDocument()
  expect(await screen.findByText('Places')).toBeInTheDocument()
  expect(await screen.findByText('admin')).toBeInTheDocument()

  expect(screen.queryByRole('menu')).not.toBeInTheDocument()

  fireEvent.click(screen.getByRole('button', { name: /admin/i }))

  const logoutLink = await screen.findByRole('menuitem', { name: 'Log out' })
  expect(logoutLink).toHaveAttribute('href', '/logout')

  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('menu')).not.toBeInTheDocument()
})

test('uses a 1px active ring on top-level menu items', () => {
  authTokenMock.mockImplementation(() => 'test-token')

  const mockedGraphql = [
    {
      request: { query: ADMIN_QUERY },
      result: { data: { myUser: { admin: false } } },
    },
    {
      request: { query: MAPBOX_QUERY },
      result: { data: { mapboxToken: false } },
    },
    {
      request: { query: CURRENT_USER_QUERY },
      result: { data: { myUser: { id: '2', username: 'alice' } } },
    },
  ]

  render(
    <MockedProvider mocks={mockedGraphql} addTypename={false}>
      <MemoryRouter initialEntries={['/albums']}>
        <MainMenu />
      </MemoryRouter>
    </MockedProvider>
  )

  const albumsLink = screen.getByText('Albums').closest('a')
  expect(albumsLink).not.toBeNull()
  expect(albumsLink).toHaveClass('ring-1')
  expect(albumsLink).not.toHaveClass('ring-4')
})

test('shows only personal settings sections for regular users', async () => {
  authTokenMock.mockImplementation(() => 'test-token')

  const mockedGraphql = [
    {
      request: { query: ADMIN_QUERY },
      result: { data: { myUser: { admin: false } } },
    },
    {
      request: { query: MAPBOX_QUERY },
      result: { data: { mapboxToken: false } },
    },
    {
      request: { query: CURRENT_USER_QUERY },
      result: { data: { myUser: { id: '2', username: 'alice' } } },
    },
  ]

  render(
    <MockedProvider mocks={mockedGraphql} addTypename={false}>
      <MemoryRouter initialEntries={['/settings']}>
        <MainMenu />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(await screen.findByText('alice')).toBeInTheDocument()
  expect(await screen.findByText('User')).toBeInTheDocument()
  expect(
    await screen.findByRole('link', { name: 'Appearance' })
  ).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Account' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'About' })).toBeInTheDocument()
  expect(
    screen.queryByRole('link', { name: 'Library statistics' })
  ).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Users' })).not.toBeInTheDocument()
})

test('uses unique svg gradient ids when rendering menu icons', async () => {
  authTokenMock.mockImplementation(() => 'test-token')

  const mockedGraphql = [
    {
      request: { query: ADMIN_QUERY },
      result: { data: { myUser: { admin: false } } },
    },
    {
      request: { query: MAPBOX_QUERY },
      result: { data: { mapboxToken: false } },
    },
    {
      request: { query: CURRENT_USER_QUERY },
      result: { data: { myUser: { id: '2', username: 'alice' } } },
    },
  ]

  render(
    <MockedProvider mocks={mockedGraphql} addTypename={false}>
      <MemoryRouter initialEntries={['/settings']}>
        <MainMenu />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(await screen.findByText('alice')).toBeInTheDocument()

  const gradientIds = Array.from(
    document.querySelectorAll('linearGradient'),
    gradient => gradient.id
  )
  expect(gradientIds.length).toBeGreaterThan(0)
  expect(new Set(gradientIds).size).toBe(gradientIds.length)
})

test('shows admin settings sections and collapses the submenu on the settings page', async () => {
  authTokenMock.mockImplementation(() => 'test-token')

  const mockedGraphql = [
    {
      request: { query: ADMIN_QUERY },
      result: { data: { myUser: { admin: true } } },
    },
    {
      request: { query: MAPBOX_QUERY },
      result: { data: { mapboxToken: false } },
    },
    {
      request: { query: CURRENT_USER_QUERY },
      result: { data: { myUser: { id: '1', username: 'admin' } } },
    },
  ]

  render(
    <MockedProvider mocks={mockedGraphql} addTypename={false}>
      <MemoryRouter initialEntries={['/settings']}>
        <MainMenu />
      </MemoryRouter>
    </MockedProvider>
  )

  expect(
    await screen.findByRole('link', { name: 'Library statistics' })
  ).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Users' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Album access' })).toBeInTheDocument()

  const mobileSettingsLink = screen.getByRole('link', { name: 'Settings' })
  const desktopSettingsButton = screen.getByRole('button', {
    name: 'Settings',
  })
  expect(mobileSettingsLink).toHaveClass('ring-1')
  expect(mobileSettingsLink).not.toHaveClass('ring-4')
  expect(desktopSettingsButton).toHaveClass('ring-1')
  expect(desktopSettingsButton).not.toHaveClass('ring-4')

  fireEvent.click(desktopSettingsButton)

  expect(
    screen.queryByRole('link', { name: 'Library statistics' })
  ).not.toBeInTheDocument()
})
