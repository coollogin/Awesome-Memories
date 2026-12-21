import React from 'react'
import { forwardRef } from 'react'
import { ReactComponent as DismissIcon } from './icons/dismissIcon.svg'

export type MessageProps = {
  header: string
  content?: string
  children?: React.ReactNode
  onDismiss?(): void
}

const Message = forwardRef(
  (
    { onDismiss, header, children, content }: MessageProps,
    ref: React.ForwardedRef<HTMLDivElement>
  ) => {
    return (
      <div
        ref={ref}
        className="relative h-[84px] overflow-hidden rounded-xl border border-blue-200 bg-blue-50/80 p-3 pr-11 shadow-md backdrop-filter backdrop-blur-md dark:border-blue-500/30 dark:bg-blue-500/15"
      >
        <button
          onClick={onDismiss}
          className="absolute right-2 top-2 flex h-7 w-7 items-center justify-center rounded-full text-gray-500 outline-none transition-colors hover:bg-gray-100 hover:text-gray-700 focus-visible:ring-2 focus-visible:ring-blue-400 dark:text-gray-300 dark:hover:bg-dark-bg dark:hover:text-gray-200"
        >
          <DismissIcon className="h-3 w-3" />
        </button>
        <h1 className="truncate pr-1 text-sm font-semibold text-gray-900 dark:text-dark-text">
          {header}
        </h1>
        <div className="mt-0.5 text-sm text-gray-600 dark:text-gray-300">
          {content}
        </div>
        {children}
      </div>
    )
  }
)

export default Message
