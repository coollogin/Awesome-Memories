import React from 'react'
import { render, screen } from '@testing-library/react'
import { SidebarSection } from './SidebarComponents'

describe('SidebarSection', () => {
  test('renders a settings-style card with an accessible heading', () => {
    render(
      <SidebarSection
        id="sidebar-details"
        title="Details"
        icon="details"
        tone="blue"
      >
        <p>Card content</p>
      </SidebarSection>
    )

    const region = screen.getByRole('region', { name: 'Details' })
    expect(region).toHaveClass(
      'rounded-2xl',
      'border',
      'border-gray-200',
      'bg-white',
      'shadow-sm'
    )
    expect(screen.getByRole('heading', { name: 'Details' })).toBeInTheDocument()
    expect(screen.getByText('Card content')).toBeInTheDocument()
  })
})
