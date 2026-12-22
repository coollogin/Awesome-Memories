import React, { useEffect, useId, useRef, useState } from 'react'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import { useQuery, gql } from '@apollo/client'
import { authToken } from '../../helpers/authentication'
import { useTranslation } from 'react-i18next'
import { mapboxEnabledQuery } from '../../__generated__/mapboxEnabledQuery'
import { tailwindClassNames } from '../../helpers/utils'
import { faceDetectionEnabled } from './__generated__/faceDetectionEnabled'
import { currentUserQuery } from './__generated__/currentUserQuery'
import { useIsAdmin } from '../routes/AuthorizedRoute'
import {
  SettingsSectionDef,
  SettingsSectionIcon,
  translateSettingsSection,
  useActiveSettingsSection,
  useSettingsSectionGroups,
} from './settingsNavigation'
import { userAvatarGradient, userInitial } from '../../helpers/avatar'

import { ReactComponent as AlbumsIcon } from './menu-icons/albums.svg'
import { ReactComponent as PeopleIcon } from './menu-icons/people.svg'
import { ReactComponent as TimelineIcon } from './menu-icons/photos.svg'
import { ReactComponent as PlacesIcon } from './menu-icons/places.svg'

export const MAPBOX_QUERY = gql`
  query mapboxEnabledQuery {
    mapboxToken
  }
`

export const FACE_DETECTION_ENABLED_QUERY = gql`
  query faceDetectionEnabled {
    siteInfo {
      faceDetectionEnabled
    }
  }
`

export const CURRENT_USER_QUERY = gql`
  query currentUserQuery {
    myUser {
      id
      username
    }
  }
`

type MenuButtonProps = {
  to: string
  exact: boolean
  label: string
  icon: React.ReactNode
}

const MenuButton = ({ to, exact, label, icon }: MenuButtonProps) => {
  return (
    <NavLink
      to={to}
      end={exact}
      className={({ isActive }) =>
        tailwindClassNames(
          `rounded-lg my-2 outline-none focus:ring-2 focus:ring-offset-2 focus:ring-offset-dark-bg focus:ring-blue-200 dark:focus:ring-blue-900`,
          {
            'ring-1 ring-blue-100 bg-blue-50 dark:ring-dark-border dark:bg-dark-bg2':
              isActive,
          }
        )
      }
    >
      <li className="flex items-center">
        <div className="flex items-center justify-center w-12 h-12 lg:w-8 lg:h-8 rounded-lg">
          {icon}
        </div>
        <span className="hidden lg:block ml-2">{label}</span>
      </li>
    </NavLink>
  )
}

const menuIconClassName = 'w-8 h-8 lg:w-6 lg:h-6'

const SettingsMenuIcon = ({ className }: { className?: string }) => {
  const gradientId = `am-menu-settings-${useId().replace(
    /[^a-zA-Z0-9_-]/g,
    ''
  )}`
  const stroke = `url(#${gradientId})`

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width={24}
      height={24}
      viewBox="0 0 24 24"
      fill="none"
      className={className}
      aria-hidden="true"
    >
      <defs>
        <linearGradient
          id={gradientId}
          x1={2}
          y1={3}
          x2={22}
          y2={21}
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" stopColor="#22D3EE" />
          <stop offset="50%" stopColor="#3B82F6" />
          <stop offset="100%" stopColor="#8B5CF6" />
        </linearGradient>
      </defs>
      <circle cx={12} cy={12} r={3.05} stroke={stroke} strokeWidth={1.85} />
      <path
        d="M 10.08 5.32 L 10.62 2.75 Q 12 1.85 13.38 2.75 L 13.92 5.32 A 6.95 6.95 0 0 1 16.83 7 L 19.32 6.18 Q 20.79 6.93 20.7 8.57 L 18.74 10.32 A 6.95 6.95 0 0 1 18.74 13.68 L 20.7 15.43 Q 20.79 17.07 19.32 17.82 L 16.83 17 A 6.95 6.95 0 0 1 13.92 18.68 L 13.38 21.25 Q 12 22.15 10.62 21.25 L 10.08 18.68 A 6.95 6.95 0 0 1 7.17 17 L 4.68 17.82 Q 3.21 17.07 3.3 15.43 L 5.26 13.68 A 6.95 6.95 0 0 1 5.26 10.32 L 3.3 8.57 Q 3.21 6.92 4.68 6.18 L 7.17 7 A 6.95 6.95 0 0 1 10.08 5.32 Z"
        stroke={stroke}
        strokeWidth={1.85}
        strokeLinejoin="round"
      />
    </svg>
  )
}

const MenuSeparator = () => (
  <hr className="hidden lg:block my-3 border-gray-200 dark:border-dark-border" />
)

const submenuLinkClass = (active: boolean) =>
  classNames(
    'flex items-center gap-2 rounded-lg px-2 py-1.5 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-blue-400',
    active
      ? 'bg-blue-50 font-semibold text-blue-700 dark:bg-blue-500/15 dark:text-blue-300'
      : 'text-gray-700 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-bg'
  )

const submenuIconClass = (active: boolean) =>
  classNames(
    'h-3.5 w-3.5 flex-shrink-0',
    active
      ? 'text-blue-600 dark:text-blue-300'
      : 'text-gray-400 dark:text-gray-500'
  )

function classNames(...values: (string | false | null | undefined)[]) {
  return values.filter(Boolean).join(' ')
}

export const MainMenu = () => {
  const { t } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const isAdmin = useIsAdmin()

  const mapboxQuery = authToken()
    ? useQuery<mapboxEnabledQuery>(MAPBOX_QUERY)
    : null
  const faceDetectionEnabledQuery = authToken()
    ? useQuery<faceDetectionEnabled>(FACE_DETECTION_ENABLED_QUERY)
    : null
  const currentUserResult = useQuery<currentUserQuery>(CURRENT_USER_QUERY, {
    skip: !authToken(),
  })

  const mapboxEnabled = !!mapboxQuery?.data?.mapboxToken
  const faceDetectionEnabled =
    !!faceDetectionEnabledQuery?.data?.siteInfo?.faceDetectionEnabled
  const username = currentUserResult.data?.myUser?.username?.trim()
  const userInitialValue = username ? userInitial(username) : ''

  const [userMenuOpen, setUserMenuOpen] = useState(false)
  const userMenuRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!userMenuOpen) {
      return
    }

    const handleMouseDown = (event: MouseEvent) => {
      if (!userMenuRef.current?.contains(event.target as Node)) {
        setUserMenuOpen(false)
      }
    }

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setUserMenuOpen(false)
      }
    }

    document.addEventListener('mousedown', handleMouseDown)
    document.addEventListener('keydown', handleKeyDown)

    return () => {
      document.removeEventListener('mousedown', handleMouseDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [userMenuOpen])

  const onSettingsPage = location.pathname.startsWith('/settings')
  const [settingsOpen, setSettingsOpen] = useState(onSettingsPage)
  useEffect(() => {
    setSettingsOpen(onSettingsPage)
  }, [onSettingsPage])

  const sectionGroups = useSettingsSectionGroups(Boolean(isAdmin))
  const visibleSections = [
    ...sectionGroups.personal,
    ...sectionGroups.admin,
    ...sectionGroups.system,
  ]
  const visibleSectionIds = visibleSections.map(section => section.id)
  const activeSectionId = useActiveSettingsSection(
    visibleSectionIds,
    onSettingsPage && settingsOpen
  )

  const handleSettingsParentClick = () => {
    if (!onSettingsPage) {
      setSettingsOpen(true)
      navigate('/settings')
      return
    }
    setSettingsOpen(current => !current)
  }

  const handleSectionClick = (
    event: React.MouseEvent<HTMLAnchorElement>,
    section: SettingsSectionDef
  ) => {
    event.preventDefault()
    if (!onSettingsPage) {
      navigate(`/settings${section.href}`)
      return
    }
    const element = document.getElementById(section.id)
    if (element) {
      const reduceMotion =
        typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches
      element.scrollIntoView({
        behavior: reduceMotion ? 'auto' : 'smooth',
        block: 'start',
      })
    }
    navigate(`/settings${section.href}`, { replace: true })
  }

  const renderSectionGroup = (
    label: string,
    sections: SettingsSectionDef[]
  ) => {
    if (sections.length === 0) return null
    return (
      <div className="flex flex-col gap-0.5">
        <span className="px-2 pb-0.5 pt-2 text-[10px] font-bold uppercase tracking-wider text-gray-400 first:pt-1 dark:text-gray-500">
          {label}
        </span>
        {sections.map(section => {
          const active = activeSectionId === section.id
          return (
            <a
              key={section.id}
              href={section.href}
              aria-current={active ? 'true' : undefined}
              onClick={event => handleSectionClick(event, section)}
              className={submenuLinkClass(active)}
            >
              <SettingsSectionIcon
                name={section.icon}
                className={submenuIconClass(active)}
              />
              <span className="truncate">
                {translateSettingsSection(t, section)}
              </span>
            </a>
          )
        })}
      </div>
    )
  }

  return (
    <>
      <div className="fixed w-full bottom-0 lg:bottom-auto lg:top-[84px] z-30 bg-white dark:bg-dark-bg shadow-separator lg:shadow-none lg:w-[244px] lg:ml-7 lg:mr-5 flex-shrink-0 lg:max-h-[calc(100vh-190px)] lg:overflow-y-auto lg:pl-1 lg:pr-1">
        <ul className="flex justify-around py-2 px-2 max-w-lg mx-auto lg:flex-col lg:p-0">
          <MenuButton
            to="/albums"
            exact
            label={t('sidemenu.albums', 'Albums')}
            icon={<AlbumsIcon className={menuIconClassName} />}
          />
          <MenuButton
            to="/timeline"
            exact
            label={t('sidemenu.photos', 'Timeline')}
            icon={<TimelineIcon className={menuIconClassName} />}
          />
          {mapboxEnabled ? (
            <MenuButton
              to="/places"
              exact
              label={t('sidemenu.places', 'Places')}
              icon={<PlacesIcon className={menuIconClassName} />}
            />
          ) : null}
          {faceDetectionEnabled ? (
            <MenuButton
              to="/people"
              exact
              label={t('sidemenu.people', 'People')}
              icon={<PeopleIcon className={menuIconClassName} />}
            />
          ) : null}
          <MenuSeparator />

          <NavLink
            to="/settings"
            aria-label={t('sidemenu.settings', 'Settings')}
            className={({ isActive }) =>
              tailwindClassNames(
                'lg:hidden rounded-lg my-2 outline-none focus:ring-2 focus:ring-offset-2 focus:ring-offset-dark-bg focus:ring-blue-200 dark:focus:ring-blue-900',
                {
                  'ring-1 ring-blue-100 bg-blue-50 dark:ring-dark-border dark:bg-dark-bg2':
                    isActive,
                }
              )
            }
          >
            <li className="flex items-center">
              <div className="flex items-center justify-center w-12 h-12 rounded-lg">
                <SettingsMenuIcon className="w-8 h-8" />
              </div>
            </li>
          </NavLink>

          <li className="hidden lg:block my-2">
            <button
              type="button"
              aria-expanded={settingsOpen}
              aria-controls="main-menu-settings-submenu"
              onClick={handleSettingsParentClick}
              className={classNames(
                'flex w-full items-center rounded-lg text-left outline-none focus:ring-2 focus:ring-offset-2 focus:ring-offset-dark-bg focus:ring-blue-200 dark:focus:ring-blue-900',
                onSettingsPage &&
                  'ring-1 ring-blue-100 bg-blue-50 dark:ring-dark-border dark:bg-dark-bg2'
              )}
            >
              <span className="flex items-center justify-center w-8 h-8 rounded-lg">
                <SettingsMenuIcon className="w-6 h-6" />
              </span>
              <span className="ml-2 flex-1 truncate">
                {t('sidemenu.settings', 'Settings')}
              </span>
              <svg
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth={2}
                strokeLinecap="round"
                strokeLinejoin="round"
                className={classNames(
                  'mr-1 h-3.5 w-3.5 text-gray-400 transition-transform',
                  settingsOpen && 'rotate-90'
                )}
                aria-hidden="true"
              >
                <path d="m9 6 6 6-6 6" />
              </svg>
            </button>

            {settingsOpen && (
              <div
                id="main-menu-settings-submenu"
                className="ml-4 mt-1 flex flex-col gap-0.5 border-l border-gray-200 pl-2.5 dark:border-dark-border"
              >
                {renderSectionGroup(
                  t('settings.sections.group_personal', 'Personal'),
                  sectionGroups.personal
                )}
                {renderSectionGroup(
                  t('settings.sections.group_admin', 'Administration'),
                  sectionGroups.admin
                )}
                {renderSectionGroup(
                  t('settings.sections.group_system', 'System'),
                  sectionGroups.system
                )}
              </div>
            )}
          </li>
        </ul>
      </div>
      {username ? (
        <div
          ref={userMenuRef}
          className="hidden lg:block fixed bottom-0 left-8 z-30 w-[240px] border-t border-gray-200 bg-white py-2 dark:border-dark-border dark:bg-dark-bg"
        >
          {userMenuOpen ? (
            <div
              role="menu"
              className="absolute bottom-full left-0 mb-2 w-full rounded-xl border border-gray-200/80 bg-white p-1 shadow-lg dark:border-dark-border dark:bg-dark-bg2"
            >
              <a
                role="menuitem"
                href="/logout"
                onClick={() => setUserMenuOpen(false)}
                className="flex w-full items-center rounded-lg px-3 py-2 text-sm font-medium text-gray-700 outline-none transition-colors hover:bg-red-50 hover:text-red-600 focus-visible:bg-red-50 focus-visible:text-red-600 focus-visible:ring-2 focus-visible:ring-red-200 dark:text-gray-200 dark:hover:bg-red-500/10 dark:hover:text-red-400 dark:focus-visible:bg-red-500/10 dark:focus-visible:text-red-400 dark:focus-visible:ring-red-500/30"
              >
                {t('settings.logout', 'Log out')}
              </a>
            </div>
          ) : null}
          <button
            type="button"
            aria-haspopup="menu"
            aria-expanded={userMenuOpen}
            onClick={() => setUserMenuOpen(open => !open)}
            className="flex w-full items-center gap-2.5 rounded-lg px-1 py-1.5 text-left outline-none transition-colors hover:bg-gray-100/80 focus-visible:ring-2 focus-visible:ring-blue-200 focus-visible:ring-offset-2 focus-visible:ring-offset-dark-bg dark:hover:bg-dark-bg2 dark:focus-visible:ring-blue-900"
          >
            <span
              className={`flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full bg-gradient-to-br ${userAvatarGradient(
                username
              )} text-xs font-semibold uppercase text-white`}
              aria-hidden="true"
            >
              {userInitialValue}
            </span>
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-semibold leading-5 text-gray-900 dark:text-dark-text">
                {username}
              </span>
              <span className="block truncate text-[11px] leading-4 text-gray-500 dark:text-gray-400">
                {isAdmin
                  ? t('settings.account.role_admin', 'Administrator')
                  : t('settings.account.role_user', 'User')}
              </span>
            </span>
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              strokeLinecap="round"
              strokeLinejoin="round"
              className="h-3.5 w-3.5 text-gray-400"
              aria-hidden="true"
            >
              <path d="m7 15 5-5 5 5" />
            </svg>
          </button>
        </div>
      ) : null}
    </>
  )
}

export default MainMenu
