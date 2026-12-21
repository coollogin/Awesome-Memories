import { fireEvent, render, screen } from '@testing-library/react'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import Message from './Message'

describe('Message', () => {
  test('renders a translucent branded notification card matching the app style', () => {
    const { container } = render(
      <Message header="Scanning media" content="1 job in progress" />
    )
    const card = container.firstElementChild

    expect(card).toHaveClass(
      'relative',
      'h-[84px]',
      'rounded-xl',
      'border',
      'border-blue-200',
      'bg-blue-50/80',
      'backdrop-filter',
      'backdrop-blur-md',
      'shadow-md',
      'dark:border-blue-500/30',
      'dark:bg-blue-500/15'
    )
  })

  test('calls onDismiss when the close button is clicked', () => {
    const onDismiss = vi.fn()
    render(<Message header="Scanning media" onDismiss={onDismiss} />)

    fireEvent.click(screen.getByRole('button'))

    expect(onDismiss).toHaveBeenCalledTimes(1)
  })
})
