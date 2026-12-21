import React from 'react'
import styled, { keyframes } from 'styled-components'
import { useTranslation } from 'react-i18next'
import { useScannerStatus } from './ScannerStatus'

const tilePulse = keyframes`
  0% {
    transform: scale(0);
  }
  40% {
    transform: scale(1);
  }
  80% {
    transform: scale(1);
  }
  100% {
    transform: scale(0);
  }
`

const LoaderRoot = styled.div`
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: 30;
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  grid-template-rows: repeat(3, 1fr);
  gap: 1px;
  width: 32px;
  height: 32px;
  pointer-events: none;
  filter: drop-shadow(0 0 6px rgba(59, 130, 246, 0.35));

  @media (max-width: 1023px) {
    right: 16px;
    bottom: 76px;
  }
`

const Tile = styled.span<{ tileColor: string; delay: string }>`
  display: block;
  width: 100%;
  height: 100%;
  background-color: ${({ tileColor }) => tileColor};
  transform: scale(0);
  transform-origin: center center;
  animation: ${tilePulse} 2s infinite linear;
  animation-delay: ${({ delay }) => delay};
`

const tiles = [
  { color: '#3B82F6', delay: '0.4s' },
  { color: '#627AF4', delay: '0.6s' },
  { color: '#8B5CF6', delay: '0.8s' },
  { color: '#2E9FF2', delay: '0.2s' },
  { color: '#3B82F6', delay: '0.4s' },
  { color: '#627AF4', delay: '0.6s' },
  { color: '#22D3EE', delay: '0s' },
  { color: '#2E9FF2', delay: '0.2s' },
  { color: '#3B82F6', delay: '0.4s' },
]

const ScannerLoader = () => {
  const { status } = useScannerStatus()
  const { t } = useTranslation()

  if (!status?.active) {
    return null
  }

  return (
    <LoaderRoot
      role="status"
      aria-label={t(
        'settings.scanner.status_scanning_title',
        'Scanning in progress'
      )}
      data-testid="scanner-loader"
    >
      {tiles.map((tile, index) => (
        <Tile
          key={index}
          tileColor={tile.color}
          delay={tile.delay}
          aria-hidden="true"
        />
      ))}
    </LoaderRoot>
  )
}

export default ScannerLoader
