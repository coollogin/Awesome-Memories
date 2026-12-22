import React, { useEffect, useMemo, useState } from 'react'

export type SettingsSectionId =
  | 'appearance'
  | 'account'
  | 'scanner'
  | 'users'
  | 'groups'
  | 'album-access'
  | 'stats'
  | 'database-backup'
  | 'about'

export type SettingsSectionGroup = 'personal' | 'admin' | 'system'

export type SettingsSectionIconName =
  | SettingsSectionId
  | 'photos'
  | 'videos'
  | 'albums'

export type SettingsSectionDef = {
  id: SettingsSectionId
  href: string
  group: SettingsSectionGroup
  icon: SettingsSectionIconName
  adminOnly: boolean
}

export const translateSettingsSection = (
  t: (key: string, defaultValue: string) => string,
  section: SettingsSectionDef
): string => {
  switch (section.id) {
    case 'appearance':
      return t('settings.sections.appearance', 'Appearance')
    case 'account':
      return t('settings.sections.account', 'Account')
    case 'users':
      return t('settings.sections.users', 'Users')
    case 'groups':
      return t('settings.sections.groups', 'Groups')
    case 'album-access':
      return t('settings.sections.album_access', 'Album access')
    case 'scanner':
      return t('settings.sections.scanner', 'Library scanner')
    case 'stats':
      return t('settings.sections.stats', 'Library statistics')
    case 'database-backup':
      return t('settings.sections.database_backup', 'Database backup')
    case 'about':
      return t('settings.sections.about', 'About')
  }
}

export const SETTINGS_SECTIONS: SettingsSectionDef[] = [
  {
    id: 'appearance',
    href: '#appearance',
    group: 'personal',
    icon: 'appearance',
    adminOnly: false,
  },
  {
    id: 'account',
    href: '#account',
    group: 'personal',
    icon: 'account',
    adminOnly: false,
  },
  {
    id: 'users',
    href: '#users',
    group: 'admin',
    icon: 'users',
    adminOnly: true,
  },
  {
    id: 'groups',
    href: '#groups',
    group: 'admin',
    icon: 'groups',
    adminOnly: true,
  },
  {
    id: 'album-access',
    href: '#album-access',
    group: 'admin',
    icon: 'album-access',
    adminOnly: true,
  },
  {
    id: 'scanner',
    href: '#scanner',
    group: 'admin',
    icon: 'scanner',
    adminOnly: true,
  },
  {
    id: 'stats',
    href: '#stats',
    group: 'system',
    icon: 'stats',
    adminOnly: true,
  },
  {
    id: 'database-backup',
    href: '#database-backup',
    group: 'system',
    icon: 'database-backup',
    adminOnly: true,
  },
  {
    id: 'about',
    href: '#about',
    group: 'system',
    icon: 'about',
    adminOnly: false,
  },
]

export const getVisibleSettingsSections = (isAdmin: boolean) =>
  SETTINGS_SECTIONS.filter(section => isAdmin || !section.adminOnly)

const iconPaths: Record<SettingsSectionIconName, React.ReactNode> = {
  photos: (
    <>
      <rect x="3" y="4.5" width="18" height="15" rx="3" />
      <circle cx="8.5" cy="9.5" r="1.6" />
      <path d="M21 15.5l-4.8-4.8L8 19" />
    </>
  ),
  albums: (
    <>
      <path d="M6.5 3.5h11A2.5 2.5 0 0 1 20 6v12a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 18V6a2.5 2.5 0 0 1 2.5-2.5z" />
      <path d="M8.5 3.5v17" />
    </>
  ),
  videos: (
    <>
      <rect x="2.5" y="5.5" width="14" height="13" rx="2.5" />
      <path d="m16.5 10 5-3v10l-5-3" />
    </>
  ),
  appearance: (
    <>
      <path d="M12 3a9 9 0 1 0 0 18h1.2a2 2 0 0 0 0-4H13a2 2 0 0 1 0-4h4a4 4 0 0 0 4-4c0-3.3-4-6-9-6Z" />
      <circle cx="7.5" cy="10.5" r="1" fill="currentColor" stroke="none" />
      <circle cx="10.5" cy="7.5" r="1" fill="currentColor" stroke="none" />
      <circle cx="15.5" cy="8.5" r="1" fill="currentColor" stroke="none" />
    </>
  ),
  account: (
    <>
      <circle cx="12" cy="8" r="4" />
      <path d="M5 20a7 7 0 0 1 14 0" />
    </>
  ),
  scanner: (
    <>
      <path d="M21 12a9 9 0 0 0-15.5-6.3L3 8" />
      <path d="M3 4v4h4" />
      <path d="M3 12a9 9 0 0 0 15.5 6.3L21 16" />
      <path d="M21 20v-4h-4" />
    </>
  ),
  users: (
    <>
      <circle cx="9" cy="8" r="3.5" />
      <path d="M2.5 20a6.5 6.5 0 0 1 13 0" />
      <path d="M16 5.2a3.5 3.5 0 0 1 0 5.6" />
      <path d="M17.5 14.6a5.5 5.5 0 0 1 4 5.4" />
    </>
  ),
  groups: (
    <>
      <path d="m12 3 9 5-9 5-9-5 9-5Z" />
      <path d="m3 12 9 5 9-5" />
      <path d="m3 16 9 5 9-5" />
    </>
  ),
  'album-access': (
    <>
      <rect x="4" y="11" width="16" height="10" rx="2" />
      <path d="M8 11V7a4 4 0 0 1 8 0v4" />
    </>
  ),
  stats: (
    <>
      <path d="M4 20V10" />
      <path d="M10 20V4" />
      <path d="M16 20v-7" />
      <path d="M22 20H2" />
    </>
  ),
  'database-backup': (
    <>
      <ellipse cx="12" cy="5.5" rx="7" ry="3" />
      <path d="M5 5.5v13c0 1.7 3.1 3 7 3s7-1.3 7-3v-13" />
      <path d="M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3" />
    </>
  ),
  about: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v6" />
      <circle cx="12" cy="7.5" r="0.8" fill="currentColor" stroke="none" />
    </>
  ),
}

type SettingsSectionIconProps = {
  name: SettingsSectionIconName
  className?: string
}

export const SettingsSectionIcon = ({
  name,
  className,
}: SettingsSectionIconProps) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth={1.8}
    strokeLinecap="round"
    strokeLinejoin="round"
    className={className}
    aria-hidden="true"
  >
    {iconPaths[name]}
  </svg>
)

export const useActiveSettingsSection = (
  sectionIds: string[],
  enabled = true
) => {
  const idsKey = sectionIds.join('|')
  const [active, setActive] = useState<string | null>(sectionIds[0] ?? null)

  useEffect(() => {
    const ids = idsKey ? idsKey.split('|') : []
    if (!enabled || ids.length === 0 || typeof window === 'undefined') {
      return
    }

    const existing = () => ids.filter(id => document.getElementById(id))

    const update = () => {
      const available = existing()
      if (available.length === 0) {
        setActive(ids[0])
        return
      }

      if (
        window.innerHeight + window.scrollY >=
        document.documentElement.scrollHeight - 4
      ) {
        setActive(available[available.length - 1])
        return
      }

      let current = available[0]
      for (const id of available) {
        const element = document.getElementById(id)
        if (element && element.getBoundingClientRect().top <= 140) {
          current = id
        }
      }
      setActive(current)
    }

    update()
    window.addEventListener('scroll', update, { passive: true })
    window.addEventListener('resize', update)

    const observer =
      typeof IntersectionObserver !== 'undefined'
        ? new IntersectionObserver(update, {
            rootMargin: '-120px 0px -55% 0px',
          })
        : null
    for (const id of existing()) {
      const element = document.getElementById(id)
      if (element) observer?.observe(element)
    }

    return () => {
      window.removeEventListener('scroll', update)
      window.removeEventListener('resize', update)
      observer?.disconnect()
    }
  }, [enabled, idsKey])

  return active
}

export const useSettingsSectionGroups = (isAdmin: boolean) => {
  const sections = useMemo(() => getVisibleSettingsSections(isAdmin), [isAdmin])
  return useMemo(
    () => ({
      personal: sections.filter(section => section.group === 'personal'),
      admin: sections.filter(section => section.group === 'admin'),
      system: sections.filter(section => section.group === 'system'),
    }),
    [sections]
  )
}
