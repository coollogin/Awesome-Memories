import { render } from '@testing-library/react'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import Messages from './Messages'

vi.mock('../../helpers/authentication.ts', () => ({
  authToken: vi.fn(() => null),
}))

describe('Messages', () => {
  test('renders the toast layer above the scanner loader', () => {
    const { container } = render(<Messages />)
    const layer = container.firstElementChild

    expect(layer).toHaveStyle({
      position: 'fixed',
      zIndex: '50',
    })
  })
})
