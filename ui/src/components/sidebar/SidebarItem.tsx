import React from 'react'

type SidebarItemProps = {
  name: string
  value: string
}

const SidebarItem = ({ name, value }: SidebarItemProps) => (
  <div className="grid grid-cols-[112px_minmax(0,1fr)] items-baseline gap-3 py-2 first:pt-0 last:pb-0">
    <dt
      className="truncate text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400"
      title={name}
    >
      {name}
    </dt>
    <dd
      className="min-w-0 break-words text-sm font-medium text-gray-900 dark:text-dark-text"
      style={{ overflowWrap: 'break-word', wordBreak: 'break-word' }}
    >
      {value}
    </dd>
  </div>
)

export default SidebarItem
