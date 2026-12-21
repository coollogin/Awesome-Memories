import { MockedProvider } from '@apollo/client/testing'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import gql from 'graphql-tag'
import React from 'react'
import { describe, expect, test, vi } from 'vitest'
import TimelineFilters from './TimelineFilters'

const EARLIEST_MEDIA_QUERY = gql`
  query earliestMedia {
    myMedia(
      order: { order_by: "date_shot", order_direction: ASC }
      paginate: { limit: 1 }
    ) {
      id
      date
    }
  }
`

const currentYear = new Date().getFullYear()

const earliestMediaMock = {
  request: { query: EARLIEST_MEDIA_QUERY },
  result: {
    data: {
      myMedia: [
        {
          __typename: 'Media',
          id: '1',
          date: `${currentYear - 3}-01-01T00:00:00Z`,
        },
      ],
    },
  },
}

const renderFilters = (props = {}) => {
  const setOnlyFavorites = vi.fn()
  const setFilterDate = vi.fn()

  const utils = render(
    <MockedProvider mocks={[earliestMediaMock]}>
      <TimelineFilters
        onlyFavorites={false}
        setOnlyFavorites={setOnlyFavorites}
        filterDate={null}
        setFilterDate={setFilterDate}
        {...props}
      />
    </MockedProvider>
  )

  return { ...utils, setOnlyFavorites, setFilterDate }
}

describe('TimelineFilters', () => {
  test('keeps the date and favorites filters collapsed in a right-aligned accordion', () => {
    renderFilters()

    const controls = screen.getByTestId('timeline-filter-controls')
    expect(controls).toHaveClass('ml-auto')

    const toggle = screen.getByRole('button', { name: /Date/ })
    expect(controls).toContainElement(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(
      screen.queryByRole('combobox', { name: 'Date' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('checkbox', { name: 'Show only favorites' })
    ).not.toBeInTheDocument()
  })

  test('opens a right-aligned horizontal panel with both filters', () => {
    const { setOnlyFavorites } = renderFilters()

    const toggle = screen.getByRole('button', { name: /Date/ })
    fireEvent.click(toggle)

    expect(toggle).toHaveAttribute('aria-expanded', 'true')

    const panelId = toggle.getAttribute('aria-controls') as string
    const panel = document.getElementById(panelId) as HTMLElement
    expect(panel.parentElement).toHaveClass('justify-end')
    expect(panel).toHaveClass('flex-row')
    expect(panel).not.toHaveClass('flex-col')

    const combobox = screen.getByRole('combobox', { name: 'Date' })
    const checkbox = screen.getByRole('checkbox', {
      name: 'Show only favorites',
    })
    expect(panel).toContainElement(combobox)
    expect(panel).toContainElement(checkbox)

    fireEvent.click(checkbox)
    expect(setOnlyFavorites).toHaveBeenCalledWith(true)
  })

  test('updates the date filter inside the accordion', async () => {
    const { setFilterDate } = renderFilters()

    fireEvent.click(screen.getByRole('button', { name: /Date/ }))
    const combobox = screen.getByRole('combobox', { name: 'Date' })
    await waitFor(() => expect(combobox).not.toBeDisabled())

    fireEvent.change(combobox, {
      target: { value: `${currentYear - 1}` },
    })

    expect(setFilterDate).toHaveBeenCalledWith(`${currentYear - 1}`)
  })

  test('gives every filter control the same height', () => {
    renderFilters()

    expect(screen.getByRole('button', { name: /Date/ })).toHaveClass('h-9')

    fireEvent.click(screen.getByRole('button', { name: /Date/ }))

    expect(
      screen.getByText('Show only favorites').closest('label')
    ).toHaveClass('h-9')
    expect(screen.getByRole('combobox', { name: 'Date' })).toHaveClass('h-9')
  })

  test('shows the active date filter on the accordion toggle', async () => {
    renderFilters({ filterDate: `${currentYear - 1}` })

    expect(
      await screen.findByRole('button', {
        name: new RegExp(`${currentYear - 1} and earlier`),
      })
    ).toBeInTheDocument()
  })
})
