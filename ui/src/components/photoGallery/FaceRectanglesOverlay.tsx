import React, { useState } from 'react'
import styled from 'styled-components'

export type FaceRectangle = {
  minX: number
  maxX: number
  minY: number
  maxY: number
}

const Overlay = styled.svg`
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  overflow: hidden;
`

type FaceRectanglesOverlayProps = {
  rectangles?: FaceRectangle[] | null
  mediaWidth?: number | null
  mediaHeight?: number | null
  fit: 'cover' | 'contain'
  revealOnHover?: boolean
}

const FaceRectanglesOverlay = ({
  rectangles,
  mediaWidth,
  mediaHeight,
  fit,
  revealOnHover = false,
}: FaceRectanglesOverlayProps) => {
  const [hoveredIndex, setHoveredIndex] = useState<number | null>(null)

  if (!rectangles || rectangles.length === 0) return null
  if (!mediaWidth || !mediaHeight || mediaWidth <= 0 || mediaHeight <= 0)
    return null

  return (
    <Overlay
      data-testid="face-rectangles-overlay"
      viewBox={`0 0 ${mediaWidth} ${mediaHeight}`}
      preserveAspectRatio={fit === 'cover' ? 'xMidYMid slice' : 'xMidYMid meet'}
      aria-hidden="true"
      focusable="false"
    >
      {rectangles.map((rectangle, index) => {
        const x = rectangle.minX * mediaWidth
        const y = rectangle.minY * mediaHeight
        const width = (rectangle.maxX - rectangle.minX) * mediaWidth
        const height = (rectangle.maxY - rectangle.minY) * mediaHeight
        const cx = x + width / 2
        const cy = y + height / 2
        const radius = Math.max(width, height) / 2

        return (
          <g key={index}>
            {revealOnHover && (
              <circle
                data-testid="face-rectangle-hover-target"
                cx={cx}
                cy={cy}
                r={radius}
                fill="transparent"
                style={{ pointerEvents: 'all' }}
                onMouseEnter={() => setHoveredIndex(index)}
                onMouseLeave={() =>
                  setHoveredIndex(current =>
                    current === index ? null : current
                  )
                }
              />
            )}
            {(!revealOnHover || hoveredIndex === index) && (
              <g data-testid="face-rectangle">
                <circle
                  cx={cx}
                  cy={cy}
                  r={radius}
                  fill="none"
                  stroke="rgba(0, 0, 0, 0.55)"
                  strokeWidth={3}
                  vectorEffect="non-scaling-stroke"
                />
                <circle
                  cx={cx}
                  cy={cy}
                  r={radius}
                  fill="none"
                  stroke="#ffffff"
                  strokeWidth={1.25}
                  vectorEffect="non-scaling-stroke"
                />
              </g>
            )}
          </g>
        )
      })}
    </Overlay>
  )
}

export default FaceRectanglesOverlay
