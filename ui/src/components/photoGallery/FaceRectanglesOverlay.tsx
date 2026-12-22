import React from 'react'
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
}

const FaceRectanglesOverlay = ({
  rectangles,
  mediaWidth,
  mediaHeight,
  fit,
}: FaceRectanglesOverlayProps) => {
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

        return (
          <g key={index} data-testid="face-rectangle">
            <rect
              x={x}
              y={y}
              width={width}
              height={height}
              fill="none"
              stroke="rgba(0, 0, 0, 0.75)"
              strokeWidth={5}
              vectorEffect="non-scaling-stroke"
            />
            <rect
              x={x}
              y={y}
              width={width}
              height={height}
              fill="none"
              stroke="#ffffff"
              strokeWidth={2}
              vectorEffect="non-scaling-stroke"
            />
          </g>
        )
      })}
    </Overlay>
  )
}

export default FaceRectanglesOverlay
