import React from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { AlbumBox } from './AlbumBox'

const longTitle = 'Интересные и красивые места на планете'

const renderAlbumBox = () =>
  render(
    <MemoryRouter>
      <AlbumBox
        album={{
          id: '1',
          title: longTitle,
          thumbnail: null,
        }}
      />
    </MemoryRouter>
  )

describe('AlbumBox', () => {
  test('shows the full album title in a tooltip on hover and hides it on leave', () => {
    renderAlbumBox()

    const link = screen.getByRole('link', { name: longTitle })
    expect(screen.queryByRole('tooltip')).toBeNull()
    expect(link).not.toHaveAttribute('title')

    fireEvent.mouseEnter(link)
    const tooltip = screen.getByRole('tooltip')
    expect(tooltip).toHaveTextContent(longTitle)
    expect(tooltip).toHaveClass('-bottom-1')
    expect(tooltip).not.toHaveClass('bottom-full')

    fireEvent.mouseLeave(link)
    expect(screen.queryByRole('tooltip')).toBeNull()
  })

  test('shows the tooltip when the card receives keyboard focus', () => {
    renderAlbumBox()

    const link = screen.getByRole('link', { name: longTitle })

    fireEvent.focus(link)
    expect(screen.getByRole('tooltip')).toHaveTextContent(longTitle)

    fireEvent.blur(link)
    expect(screen.queryByRole('tooltip')).toBeNull()
  })

  test('keeps the grid title truncated to one line', () => {
    renderAlbumBox()

    expect(screen.getByText(longTitle)).toHaveClass('whitespace-nowrap')
    expect(screen.getByText(longTitle)).toHaveClass('overflow-ellipsis')
  })

  test('hides the caption while the tooltip covers it', () => {
    renderAlbumBox()

    const link = screen.getByRole('link', { name: longTitle })
    const caption = screen.getByText(longTitle)

    fireEvent.mouseEnter(link)
    expect(caption).toHaveClass('invisible')

    fireEvent.mouseLeave(link)
    expect(caption).not.toHaveClass('invisible')
  })
})
