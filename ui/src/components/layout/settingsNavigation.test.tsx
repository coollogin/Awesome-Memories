import { renderHook } from '@testing-library/react'
import { describe, expect, test } from 'vitest'
import {
  getVisibleSettingsSections,
  useSettingsSectionGroups,
} from './settingsNavigation'

describe('getVisibleSettingsSections', () => {
  test('regular users only see personal sections and about', () => {
    const sections = getVisibleSettingsSections(false)
    expect(sections.map(section => section.id)).toEqual([
      'appearance',
      'account',
      'about',
    ])
  })

  test('administrators see all sections in page order', () => {
    const sections = getVisibleSettingsSections(true)
    expect(sections.map(section => section.id)).toEqual([
      'appearance',
      'account',
      'users',
      'groups',
      'album-access',
      'scanner',
      'stats',
      'database-backup',
      'about',
    ])
    expect(getVisibleSettingsSections(false)).not.toContainEqual(
      expect.objectContaining({ id: 'database-backup' })
    )
  })

  test('administrators see database backup in the system group before about', () => {
    const { result } = renderHook(() => useSettingsSectionGroups(true))

    expect(result.current.system.map(section => section.id)).toEqual([
      'stats',
      'database-backup',
      'about',
    ])
  })
})
