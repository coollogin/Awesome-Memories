import { fireEvent, render, screen } from '@testing-library/react'
import React from 'react'
import { afterEach, expect, test } from 'vitest'
import useURLParameters from './useURLParameters'

const Writer = () => {
  const params = useURLParameters()

  return (
    <button type="button" onClick={() => params.setParam('panel', 'acl')}>
      Set panel
    </button>
  )
}

const Reader = () => {
  const params = useURLParameters()

  return <span data-testid="panel">{params.getParam('panel') ?? 'none'}</span>
}

afterEach(() => {
  window.history.replaceState({}, '', '/')
})

test('synchronizes URL params between hook instances', () => {
  window.history.replaceState({}, '', '/album/1')
  render(
    <>
      <Writer />
      <Reader />
    </>
  )

  expect(screen.getByTestId('panel')).toHaveTextContent('none')

  fireEvent.click(screen.getByRole('button', { name: 'Set panel' }))

  expect(screen.getByTestId('panel')).toHaveTextContent('acl')
  expect(window.location.search).toBe('?panel=acl')
})
