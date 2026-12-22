import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import React from 'react'
import { gql } from '@apollo/client'
import LoginPage from './LoginPage'
import * as authentication from '../../helpers/authentication'
import { unstable_HistoryRouter as HistoryRouter } from 'react-router-dom'
import { createMemoryHistory } from 'history'
import { MockedProvider } from '@apollo/client/testing'
import { mockInitialSetupGraphql } from './loginTestHelpers'

vi.mock('../../helpers/authentication.ts')

const authToken = vi.mocked(authentication.authToken)

const authorizeMutation = gql`
  mutation Authorize($username: String!, $password: String!) {
    authorizeUser(username: $username, password: $password) {
      success
      status
      token
      retryAfterSeconds
    }
  }
`

const mockAuthorizeGraphql = (
  result: {
    success: boolean
    status: string
    token: string | null
    retryAfterSeconds: number
  },
  username = 'alice',
  password = 'wrong-password'
) => ({
  request: {
    query: authorizeMutation,
    variables: { username, password },
  },
  result: {
    data: {
      authorizeUser: result,
    },
  },
})

const renderLoginPage = (
  mocks: React.ComponentProps<typeof MockedProvider>['mocks']
) => {
  const history = createMemoryHistory({
    initialEntries: ['/login'],
  })

  render(
    <MockedProvider mocks={mocks}>
      <HistoryRouter history={history}>
        <LoginPage />
      </HistoryRouter>
    </MockedProvider>
  )

  return history
}

const submitLogin = async (username: string, password: string) => {
  const user = userEvent.setup()
  await user.type(screen.getByLabelText('Username'), username)
  await user.type(screen.getByLabelText('Password'), password)
  await user.click(screen.getByDisplayValue('Sign in'))
}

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
    authToken.mockImplementation(() => undefined)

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
    authToken.mockImplementation(() => undefined)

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
    authToken.mockImplementation(() => undefined)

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
    authToken.mockImplementation(() => undefined)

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

  test('Shows an error for invalid credentials', async () => {
    authToken.mockImplementation(() => undefined)

    renderLoginPage([
      mockInitialSetupGraphql(false),
      mockAuthorizeGraphql({
        success: false,
        status: 'invalid credentials',
        token: null,
        retryAfterSeconds: 0,
      }),
    ])

    await submitLogin('alice', 'wrong-password')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('invalid credentials')
    expect(screen.getByDisplayValue('Sign in')).not.toBeDisabled()
  })

  test('Disables sign in and shows a countdown while blocked', async () => {
    authToken.mockImplementation(() => undefined)

    renderLoginPage([
      mockInitialSetupGraphql(false),
      mockAuthorizeGraphql({
        success: false,
        status: 'too many login attempts',
        token: null,
        retryAfterSeconds: 3600,
      }),
    ])

    await submitLogin('alice', 'wrong-password')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent(
      /Too many sign-in attempts\. Try again in \d+:\d{2}:\d{2}\./
    )
    expect(screen.getByDisplayValue('Sign in')).toBeDisabled()
  })

  test('Re-enables sign in after the block expires', async () => {
    authToken.mockImplementation(() => undefined)

    renderLoginPage([
      mockInitialSetupGraphql(false),
      mockAuthorizeGraphql({
        success: false,
        status: 'too many login attempts',
        token: null,
        retryAfterSeconds: 1,
      }),
    ])

    await submitLogin('alice', 'wrong-password')

    const button = screen.getByDisplayValue('Sign in')
    await waitFor(() => expect(button).toBeDisabled())
    await waitFor(() => expect(button).not.toBeDisabled(), { timeout: 3000 })
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
