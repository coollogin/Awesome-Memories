import React from 'react'
import { fireEvent, render, screen, within } from '@testing-library/react'
import FaceRectanglesOverlay from './FaceRectanglesOverlay'

test('maps normalized face rectangles to the media coordinates for previews', () => {
  render(
    <FaceRectanglesOverlay
      fit="cover"
      mediaWidth={200}
      mediaHeight={100}
      rectangles={[
        {
          minX: 0.1,
          maxX: 0.3,
          minY: 0.2,
          maxY: 0.6,
        },
      ]}
    />
  )

  const overlay = screen.getByTestId('face-rectangles-overlay')
  expect(overlay).toHaveAttribute('viewBox', '0 0 200 100')
  expect(overlay).toHaveAttribute('preserveAspectRatio', 'xMidYMid slice')
  expect(overlay).toHaveAttribute('aria-hidden', 'true')

  const faceFrame = within(overlay).getByTestId('face-rectangle')
  const circles = faceFrame.querySelectorAll('circle')
  expect(faceFrame.querySelector('rect')).toBeNull()
  expect(circles).toHaveLength(2)
  expect(
    within(overlay).queryByTestId('face-rectangle-hover-target')
  ).not.toBeInTheDocument()
  const circle = circles[1]
  expect(Number(circle.getAttribute('cx'))).toBeCloseTo(40)
  expect(Number(circle.getAttribute('cy'))).toBeCloseTo(40)
  expect(Number(circle.getAttribute('r'))).toBeCloseTo(20)
  expect(circle).toHaveAttribute('stroke-width', '1.25')
})

test('uses meet alignment for fullscreen presentation', () => {
  render(
    <FaceRectanglesOverlay
      fit="contain"
      mediaWidth={300}
      mediaHeight={200}
      rectangles={[
        {
          minX: 0.25,
          maxX: 0.75,
          minY: 0.5,
          maxY: 0.75,
        },
      ]}
    />
  )

  expect(screen.getByTestId('face-rectangles-overlay')).toHaveAttribute(
    'preserveAspectRatio',
    'xMidYMid meet'
  )
})

test('renders each face rectangle for a media item', () => {
  render(
    <FaceRectanglesOverlay
      fit="cover"
      mediaWidth={100}
      mediaHeight={100}
      rectangles={[
        { minX: 0.1, maxX: 0.2, minY: 0.1, maxY: 0.2 },
        { minX: 0.6, maxX: 0.8, minY: 0.5, maxY: 0.7 },
      ]}
    />
  )

  expect(screen.getAllByTestId('face-rectangle')).toHaveLength(2)
})

test('reveals a face frame only while its face area is hovered', () => {
  render(
    <FaceRectanglesOverlay
      fit="cover"
      mediaWidth={200}
      mediaHeight={100}
      revealOnHover
      rectangles={[{ minX: 0.1, maxX: 0.3, minY: 0.2, maxY: 0.6 }]}
    />
  )

  const overlay = screen.getByTestId('face-rectangles-overlay')
  expect(
    within(overlay).queryByTestId('face-rectangle')
  ).not.toBeInTheDocument()

  const hoverTarget = within(overlay).getByTestId('face-rectangle-hover-target')
  expect(hoverTarget).toHaveAttribute('fill', 'transparent')
  expect(hoverTarget).toHaveStyle({ pointerEvents: 'all' })

  fireEvent.mouseEnter(hoverTarget)
  const faceFrame = within(overlay).getByTestId('face-rectangle')
  expect(faceFrame.querySelectorAll('circle')).toHaveLength(2)

  fireEvent.mouseLeave(hoverTarget)
  expect(
    within(overlay).queryByTestId('face-rectangle')
  ).not.toBeInTheDocument()
})

test('reveals only the hovered face when several faces are present', () => {
  render(
    <FaceRectanglesOverlay
      fit="cover"
      mediaWidth={100}
      mediaHeight={100}
      revealOnHover
      rectangles={[
        { minX: 0.1, maxX: 0.2, minY: 0.1, maxY: 0.2 },
        { minX: 0.6, maxX: 0.8, minY: 0.5, maxY: 0.7 },
      ]}
    />
  )

  const hoverTargets = screen.getAllByTestId('face-rectangle-hover-target')
  expect(hoverTargets).toHaveLength(2)
  expect(screen.queryByTestId('face-rectangle')).not.toBeInTheDocument()

  fireEvent.mouseEnter(hoverTargets[0])
  expect(screen.getAllByTestId('face-rectangle')).toHaveLength(1)

  fireEvent.mouseEnter(hoverTargets[1])
  expect(screen.getAllByTestId('face-rectangle')).toHaveLength(1)

  fireEvent.mouseLeave(hoverTargets[1])
  expect(screen.queryByTestId('face-rectangle')).not.toBeInTheDocument()
})

test('renders nothing without rectangles or media dimensions', () => {
  const { rerender } = render(
    <FaceRectanglesOverlay fit="cover" mediaWidth={100} mediaHeight={100} />
  )
  expect(
    screen.queryByTestId('face-rectangles-overlay')
  ).not.toBeInTheDocument()

  rerender(
    <FaceRectanglesOverlay
      fit="cover"
      mediaWidth={0}
      mediaHeight={100}
      rectangles={[{ minX: 0.1, maxX: 0.2, minY: 0.1, maxY: 0.2 }]}
    />
  )
  expect(
    screen.queryByTestId('face-rectangles-overlay')
  ).not.toBeInTheDocument()
})
