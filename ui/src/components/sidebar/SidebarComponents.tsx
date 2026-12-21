import React from 'react'
import SettingsPanel, {
  SettingsPanelTone,
} from '../../Pages/SettingsPage/SettingsPanel'

export type SidebarSectionIconName =
  | 'details'
  | 'album'
  | 'metadata'
  | 'people'
  | 'location'
  | 'download'
  | 'sharing'
  | 'cover'
  | 'access'
  | 'faces'

const iconPaths: Record<SidebarSectionIconName, React.ReactNode> = {
  details: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5" />
      <circle cx="12" cy="8" r="0.8" fill="currentColor" stroke="none" />
    </>
  ),
  album: (
    <>
      <path d="M6.5 3.5h11A2.5 2.5 0 0 1 20 6v12a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 18V6a2.5 2.5 0 0 1 2.5-2.5z" />
      <path d="M8.5 3.5v17" />
    </>
  ),
  metadata: (
    <>
      <path d="M20 12.5 12.5 20a2 2 0 0 1-2.8 0L3 13.3V3h10.3l6.7 6.7a2 2 0 0 1 0 2.8Z" />
      <circle cx="8" cy="8" r="1.2" />
    </>
  ),
  people: (
    <>
      <circle cx="9" cy="8" r="3.5" />
      <path d="M2.5 20a6.5 6.5 0 0 1 13 0" />
      <path d="M16 5.2a3.5 3.5 0 0 1 0 5.6" />
      <path d="M17.5 14.6a5.5 5.5 0 0 1 4 5.4" />
    </>
  ),
  location: (
    <>
      <path d="M20 10c0 6-8 11-8 11s-8-5-8-11a8 8 0 0 1 16 0Z" />
      <circle cx="12" cy="10" r="2.8" />
    </>
  ),
  download: (
    <>
      <path d="M12 3v12" />
      <path d="m7 10 5 5 5-5" />
      <path d="M4 20h16" />
    </>
  ),
  sharing: (
    <>
      <circle cx="18" cy="5" r="3" />
      <circle cx="6" cy="12" r="3" />
      <circle cx="18" cy="19" r="3" />
      <path d="m8.6 10.5 6.8-4" />
      <path d="m8.6 13.5 6.8 4" />
    </>
  ),
  cover: (
    <>
      <rect x="3" y="4.5" width="18" height="15" rx="3" />
      <circle cx="8.5" cy="9.5" r="1.6" />
      <path d="M21 15.5l-4.8-4.8L8 19" />
    </>
  ),
  access: (
    <>
      <rect x="4" y="11" width="16" height="10" rx="2" />
      <path d="M8 11V7a4 4 0 0 1 8 0v4" />
    </>
  ),
  faces: (
    <>
      <path d="M4 7V4h3" />
      <path d="M20 7V4h-3" />
      <path d="M4 17v3h3" />
      <path d="M20 17v3h-3" />
      <circle cx="12" cy="11" r="3" />
      <path d="M7 18a5 5 0 0 1 10 0" />
    </>
  ),
}

type SidebarSectionIconProps = {
  name: SidebarSectionIconName
  className?: string
}

export const SidebarSectionIcon = ({
  name,
  className,
}: SidebarSectionIconProps) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth={1.8}
    strokeLinecap="round"
    strokeLinejoin="round"
    className={className ?? 'h-5 w-5'}
    aria-hidden="true"
  >
    {iconPaths[name]}
  </svg>
)

type SidebarSectionProps = {
  id: string
  title: React.ReactNode
  icon: SidebarSectionIconName
  tone?: SettingsPanelTone
  description?: React.ReactNode
  footer?: React.ReactNode
  flush?: boolean
  children: React.ReactNode
}

export const SidebarSection = ({
  id,
  title,
  icon,
  tone = 'blue',
  description,
  footer,
  flush,
  children,
}: SidebarSectionProps) => (
  <SettingsPanel
    id={id}
    tone={tone}
    icon={<SidebarSectionIcon name={icon} className="h-5 w-5" />}
    title={title}
    description={description}
    footer={footer}
    flush={flush}
    testId="sidebar-section"
  >
    {children}
  </SettingsPanel>
)
