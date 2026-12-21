import React from 'react'

type MessageBoxProps = {
  message?: string | null
  show?: boolean
  type?: 'neutral' | 'positive' | 'negative'
}

const MessageBox = ({ message, show, type }: MessageBoxProps) => {
  if (!show) return null

  let variant =
    'border-gray-200 bg-gray-50 text-gray-700 dark:border-dark-border dark:bg-dark-bg dark:text-gray-300'
  if (type == 'positive')
    variant =
      'border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-200'
  if (type == 'negative')
    variant =
      'border-red-200 bg-red-50 text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300'

  return (
    <div
      role={type == 'negative' ? 'alert' : undefined}
      className={`my-4 rounded-xl border px-3.5 py-2.5 text-sm leading-relaxed ${variant}`}
    >
      {message}
    </div>
  )
}

export default MessageBox
