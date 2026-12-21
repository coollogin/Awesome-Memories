import React from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'
import AlbumFilter from './AlbumFilter'
import { OrderDirection } from '../../__generated__/globalTypes'

vi.mock('../../helpers/authentication', () => ({
  authToken: () => 'token',
}))

const ordering = {
  orderBy: 'date_shot',
  orderDirection: OrderDirection.ASC,
}

const openSortAccordion = () =>
  fireEvent.click(screen.getByRole('button', { name: /Sort/ }))

describe('AlbumFilter', () => {
  test('renders the leading slot and right-aligns the filter controls', () => {
    render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={vi.fn()}
        ordering={ordering}
        setOrdering={vi.fn()}
        leading={<button type="button">Back</button>}
      />
    )

    expect(screen.getByRole('button', { name: 'Back' })).toBeInTheDocument()
    const controls = screen.getByTestId('album-filter-controls')
    expect(controls).toHaveClass('ml-auto')
    expect(controls).toContainElement(
      screen.getByRole('button', { name: /Sort/ })
    )
    expect(screen.queryByText('Show only favorites')).not.toBeInTheDocument()
  })

  test('keeps the favorites filter inside the same accordion panel', () => {
    const setOnlyFavorites = vi.fn()
    render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={setOnlyFavorites}
        ordering={ordering}
        setOrdering={vi.fn()}
      />
    )

    expect(screen.queryByText('Show only favorites')).not.toBeInTheDocument()

    const toggle = screen.getByRole('button', { name: /Sort/ })
    fireEvent.click(toggle)

    const checkbox = screen.getByRole('checkbox', {
      name: 'Show only favorites',
    })
    const panelId = toggle.getAttribute('aria-controls')
    const panel = document.getElementById(panelId as string)
    expect(panel).toHaveClass('flex-row')
    expect(panel).not.toHaveClass('flex-col')
    expect(panel).toContainElement(checkbox)

    fireEvent.click(checkbox)

    expect(setOnlyFavorites).toHaveBeenCalledWith(true)
  })

  test('keeps sort controls collapsed under an accordion until toggled', () => {
    render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={vi.fn()}
        ordering={ordering}
        setOrdering={vi.fn()}
      />
    )

    const toggle = screen.getByRole('button', { name: /Sort/ })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('Sort direction')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('combobox', { name: 'Sort by' })
    ).not.toBeInTheDocument()

    fireEvent.click(toggle)

    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    const combobox = screen.getByRole('combobox', { name: 'Sort by' })
    expect(combobox).toBeInTheDocument()
    expect(screen.getByLabelText('Sort direction')).toBeInTheDocument()
    const panelId = toggle.getAttribute('aria-controls')
    expect(panelId).toBeTruthy()
    expect(document.getElementById(panelId as string)).toContainElement(
      combobox
    )

    fireEvent.click(toggle)

    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('Sort direction')).not.toBeInTheDocument()
  })

  test('gives every filter control the same height', () => {
    render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={vi.fn()}
        ordering={ordering}
        setOrdering={vi.fn()}
      />
    )

    expect(screen.getByRole('button', { name: /Sort/ })).toHaveClass('h-9')

    openSortAccordion()

    expect(
      screen.getByText('Show only favorites').closest('label')
    ).toHaveClass('h-9')
    expect(screen.getByRole('combobox', { name: 'Sort by' })).toHaveClass('h-9')
    const directionButton = screen.getByLabelText('Sort direction')
    expect(directionButton).toHaveClass('h-9')
    expect(directionButton).toHaveClass('w-9')
  })

  test('highlights the arrow that matches the sort direction', () => {
    const { unmount } = render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={vi.fn()}
        ordering={ordering}
        setOrdering={vi.fn()}
      />
    )

    openSortAccordion()

    expect(screen.getByTestId('sort-arrow-up')).not.toHaveClass('opacity-30')
    expect(screen.getByTestId('sort-arrow-down')).toHaveClass('opacity-30')

    unmount()

    render(
      <AlbumFilter
        onlyFavorites={false}
        setOnlyFavorites={vi.fn()}
        ordering={{
          orderBy: 'date_shot',
          orderDirection: OrderDirection.DESC,
        }}
        setOrdering={vi.fn()}
      />
    )

    openSortAccordion()

    expect(screen.getByTestId('sort-arrow-up')).toHaveClass('opacity-30')
    expect(screen.getByTestId('sort-arrow-down')).not.toHaveClass('opacity-30')
  })
})
