import React from 'react'
import classNames from 'classnames'
import {
  Button,
  ButtonSize,
  ButtonVariant,
  IconButton,
  buttonClass,
} from '../../primitives/Button'

export type SettingsPanelTone =
  | 'blue'
  | 'violet'
  | 'emerald'
  | 'amber'
  | 'rose'
  | 'slate'

const toneClasses: Record<SettingsPanelTone, string> = {
  blue: 'bg-blue-50 text-blue-600 dark:bg-blue-500/15 dark:text-blue-300',
  violet:
    'bg-violet-50 text-violet-600 dark:bg-violet-500/15 dark:text-violet-300',
  emerald:
    'bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-300',
  amber: 'bg-amber-50 text-amber-600 dark:bg-amber-500/15 dark:text-amber-300',
  rose: 'bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-300',
  slate: 'bg-gray-100 text-gray-600 dark:bg-dark-bg2 dark:text-gray-300',
}

export const settingsPanelToneClasses = toneClasses

type SettingsPanelProps = {
  id: string
  icon: React.ReactNode
  tone?: SettingsPanelTone
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
  footer?: React.ReactNode
  flush?: boolean
  testId?: string
  children: React.ReactNode
}

const SettingsPanel = ({
  id,
  icon,
  tone = 'blue',
  title,
  description,
  action,
  footer,
  flush,
  testId,
  children,
}: SettingsPanelProps) => (
  <section
    id={id}
    data-testid={testId}
    aria-labelledby={`${id}-heading`}
    className="scroll-mt-24 mb-4 overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-sm dark:border-dark-border dark:bg-dark-bg2"
  >
    <div className="flex flex-wrap items-start gap-3 border-b border-gray-200 px-5 py-4 dark:border-dark-border">
      <div
        className={classNames(
          'flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl',
          toneClasses[tone]
        )}
      >
        {icon}
      </div>
      <div className="min-w-0 flex-1">
        <h2
          id={`${id}-heading`}
          className="text-base font-semibold leading-tight tracking-tight text-gray-900 dark:text-dark-text"
        >
          {title}
        </h2>
        {description && (
          <p className="mt-0.5 text-xs leading-relaxed text-gray-500 dark:text-gray-400">
            {description}
          </p>
        )}
      </div>
      {action && <div className="flex-shrink-0 pt-0.5">{action}</div>}
    </div>
    <div className={flush ? '' : 'px-5 py-4'}>{children}</div>
    {footer && (
      <div className="flex items-center gap-2 border-t border-gray-200 bg-gray-50 px-5 py-2.5 text-xs text-gray-500 dark:border-dark-border dark:bg-dark-bg dark:text-gray-400">
        {footer}
      </div>
    )}
  </section>
)

export const settingsButtonClass = buttonClass
export type SettingsButtonVariant = ButtonVariant
export type SettingsButtonSize = ButtonSize
export const SettingsButton = Button
export const SettingsIconButton = IconButton

export const SettingsPanelCheckNote = ({
  children,
}: {
  children: React.ReactNode
}) => (
  <span className="flex items-center gap-1.5">
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400"
      aria-hidden="true"
    >
      <path d="m5 12 5 5L20 7" />
    </svg>
    {children}
  </span>
)

export default SettingsPanel
