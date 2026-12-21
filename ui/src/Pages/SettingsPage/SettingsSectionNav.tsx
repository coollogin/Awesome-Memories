import React, { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import classNames from 'classnames'
import {
  SettingsSectionIcon,
  getVisibleSettingsSections,
  useActiveSettingsSection,
  useSettingsSectionGroups,
} from '../../components/layout/settingsNavigation'

type SettingsSectionsDisclosureProps = {
  isAdmin: boolean
}

const SettingsSectionsDisclosure = ({
  isAdmin,
}: SettingsSectionsDisclosureProps) => {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const sections = useMemo(() => getVisibleSettingsSections(isAdmin), [isAdmin])
  const sectionIds = useMemo(
    () => sections.map(section => section.id),
    [sections]
  )
  const activeId = useActiveSettingsSection(sectionIds)
  const groups = useSettingsSectionGroups(isAdmin)

  const activeSection =
    sections.find(section => section.id === activeId) ?? sections[0]

  useEffect(() => {
    if (!open) return
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [open])

  const scrollToSection = (
    event: React.MouseEvent<HTMLAnchorElement>,
    id: string
  ) => {
    const element = document.getElementById(id)
    if (element) {
      event.preventDefault()
      element.scrollIntoView({ behavior: 'smooth', block: 'start' })
      if (window.history?.replaceState) {
        window.history.replaceState(null, '', `#${id}`)
      }
    }
    setOpen(false)
  }

  const groupLabels: { key: keyof typeof groups; label: string }[] = [
    {
      key: 'personal',
      label: t('settings.sections.group_personal', 'Personal'),
    },
    {
      key: 'admin',
      label: t('settings.sections.group_admin', 'Administration'),
    },
    {
      key: 'system',
      label: t('settings.sections.group_system', 'System'),
    },
  ]

  return (
    <div className="mb-4 lg:hidden">
      <button
        type="button"
        aria-expanded={open}
        aria-controls="settings-mobile-sections"
        onClick={() => setOpen(current => !current)}
        className={classNames(
          'flex h-11 w-full items-center gap-2 rounded-xl border bg-white px-3 text-left text-sm font-semibold text-gray-900 shadow-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-blue-400 dark:bg-dark-bg2 dark:text-dark-text',
          open
            ? 'border-blue-300 bg-blue-50 dark:border-blue-500/40 dark:bg-blue-500/10'
            : 'border-gray-200 dark:border-dark-border'
        )}
      >
        <SettingsSectionIcon
          name="appearance"
          className="h-4 w-4 text-gray-500 dark:text-gray-400"
        />
        <span>{t('settings.sections.title', 'Settings sections')}</span>
        <span className="ml-auto text-xs font-medium text-gray-500 dark:text-gray-400">
          {activeSection
            ? t(activeSection.labelKey, activeSection.defaultLabel)
            : ''}
        </span>
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
          strokeLinejoin="round"
          className={classNames(
            'h-4 w-4 text-gray-500 transition-transform dark:text-gray-400',
            open && 'rotate-180'
          )}
          aria-hidden="true"
        >
          <path d="m6 9 6 6 6-6" />
        </svg>
      </button>

      {open && (
        <nav
          id="settings-mobile-sections"
          aria-label={t('settings.sections.title', 'Settings sections')}
          className="mt-2 flex flex-col gap-0.5 rounded-xl border border-gray-200 bg-white p-1.5 shadow-sm dark:border-dark-border dark:bg-dark-bg2"
        >
          {groupLabels.map(group =>
            groups[group.key].length > 0 ? (
              <React.Fragment key={group.key}>
                <span className="px-2 pb-0.5 pt-2 text-[10px] font-bold uppercase tracking-wider text-gray-400 first:pt-1 dark:text-gray-500">
                  {group.label}
                </span>
                {groups[group.key].map(section => {
                  const active = activeId === section.id
                  return (
                    <a
                      key={section.id}
                      href={section.href}
                      aria-current={active ? 'true' : undefined}
                      onClick={event => scrollToSection(event, section.id)}
                      className={classNames(
                        'flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors',
                        active
                          ? 'bg-blue-50 font-semibold text-blue-700 dark:bg-blue-500/15 dark:text-blue-300'
                          : 'text-gray-700 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-bg'
                      )}
                    >
                      <SettingsSectionIcon
                        name={section.icon}
                        className={classNames(
                          'h-4 w-4',
                          active
                            ? 'text-blue-600 dark:text-blue-300'
                            : 'text-gray-400 dark:text-gray-500'
                        )}
                      />
                      {t(section.labelKey, section.defaultLabel)}
                    </a>
                  )
                })}
              </React.Fragment>
            ) : null
          )}
        </nav>
      )}
    </div>
  )
}

export default SettingsSectionsDisclosure
