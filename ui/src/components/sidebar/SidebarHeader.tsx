import React, { useContext } from 'react'

import { ReactComponent as CloseIcon } from './icons/closeSidebarIcon.svg'
import { ReactComponent as PinIconOutline } from './icons/pinSidebarIconOutline.svg'
import { ReactComponent as PinIconFilled } from './icons/pinSidebarIconFilled.svg'
import { SettingsIconButton } from '../../Pages/SettingsPage/SettingsPanel'
import { SidebarContext } from './Sidebar'

type SidebarHeaderProps = {
  title: string
}

const SidebarHeader = ({ title }: SidebarHeaderProps) => {
  const { updateSidebar, setPinned, pinned } = useContext(SidebarContext)

  const PinIcon = pinned ? PinIconFilled : PinIconOutline

  return (
    <div className="sticky top-0 z-20 flex items-center gap-1 border-b border-gray-200 bg-gray-50 px-3 py-2.5 dark:border-dark-border dark:bg-dark-bg">
      <SettingsIconButton
        className={pinned ? 'lg:hidden' : ''}
        title="Close sidebar"
        aria-label="Close sidebar"
        onClick={() => updateSidebar(null)}
      >
        <CloseIcon className="h-3 w-3" />
      </SettingsIconButton>
      <h1 className="min-w-0 flex-1 truncate text-sm font-semibold tracking-tight text-gray-900 dark:text-dark-text">
        {title}
      </h1>
      <SettingsIconButton
        className="hidden lg:inline-flex"
        title="Pin sidebar"
        aria-label="Pin sidebar"
        onClick={() => setPinned(!pinned)}
      >
        <PinIcon className="h-4 w-4" />
      </SettingsIconButton>
    </div>
  )
}

export default SidebarHeader
