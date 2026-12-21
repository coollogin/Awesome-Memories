import { render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import LoginPage from './LoginPage'
import * as authentication from '../../helpers/authentication'
import { unstable_HistoryRouter as HistoryRouter } from 'react-router-dom'
import { createMemoryHistory } from 'history'
import { MockedProvider } from '@apollo/client/testing'
import { mockInitialSetupGraphql } from './loginTestHelpers'

vi.mock('../../helpers/authentication.ts')

const authToken = vi.mocked(authentication.authToken)

describe('Login page redirects', () => {
  test('Auth token redirect', async () => {
    authToken.mockImplementation(() => 'some-token')

    const history = createMemoryHistory({
      initialEntries: ['/login'],
    })

    render(
      <MockedProvider mocks={[]}>
        <HistoryRouter history={history}>
          <LoginPage />
        </HistoryRouter>
      </MockedProvider>
    )

    await waitFor(() => {
      expect(history.location.pathname).toBe('/')
    })
  })

  test('Initial setup redirect', async () => {
    authToken.mockImplementation(() => null)

    const history = createMemoryHistory({
      initialEntries: ['/login'],
    })

    render(
      <MockedProvider mocks={[mockInitialSetupGraphql(true)]}>
        <HistoryRouter history={history}>
          <LoginPage />
        </HistoryRouter>
      </MockedProvider>
    )

    await waitFor(() => {
      expect(history.location.pathname).toBe('/initialSetup')
    })
  })
})

describe('Login page', () => {
  test('Render login form', () => {
    authToken.mockImplementation(() => null)

    const history = createMemoryHistory({
      initialEntries: ['/login'],
    })

    render(
      <MockedProvider mocks={[mockInitialSetupGraphql(false)]}>
        <HistoryRouter history={history}>
          <LoginPage />
        </HistoryRouter>
      </MockedProvider>
    )

    expect(screen.getByLabelText('Username')).toBeInTheDocument()
    expect(screen.getByLabelText('Password')).toBeInTheDocument()
    expect(screen.getByDisplayValue('Sign in')).toBeInTheDocument()
  })

  test('Password field spans the full form width', () => {
    authToken.mockImplementation(() => null)

    const history = createMemoryHistory({
      initialEntries: ['/login'],
    })

    render(
      <MockedProvider mocks={[mockInitialSetupGraphql(false)]}>
        <HistoryRouter history={history}>
          <LoginPage />
        </HistoryRouter>
      </MockedProvider>
    )

    expect(screen.getByLabelText('Password').parentElement).toHaveClass(
      'w-full'
    )
  })

  test('Inputs use the same 1px border as the search field', () => {
    authToken.mockImplementation(() => null)

    const history = createMemoryHistory({
      initialEntries: ['/login'],
    })

    render(
      <MockedProvider mocks={[mockInitialSetupGraphql(false)]}>
        <HistoryRouter history={history}>
          <LoginPage />
        </HistoryRouter>
      </MockedProvider>
    )

    for (const label of ['Username', 'Password']) {
      const input = screen.getByLabelText(label)
      expect(input).toHaveClass(
        'rounded-lg',
        'border',
        'bg-white',
        'border-gray-300',
        'focus:border-blue-400',
        'dark:focus:border-blue-400',
        'dark:bg-dark-input-bg',
        'dark:border-dark-input-border'
      )
      expect(input).not.toHaveClass('focus:ring-1')
      expect(input).not.toHaveClass('focus:ring-2')
      expect(input).not.toHaveClass('focus:ring-blue-400')
      expect(input).not.toHaveClass('focus:ring-opacity-50')
    }
  })
})
