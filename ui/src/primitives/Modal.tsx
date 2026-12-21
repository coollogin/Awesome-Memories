import React from 'react'
import { Dialog } from '@headlessui/react'
import { Button } from './Button'

export type ModalAction = {
  key: string
  label: string
  variant?: 'negative' | 'positive' | 'default'
  disabled?: boolean
  onClick(event: React.MouseEvent<HTMLButtonElement>): void
}

export type ModalProps = {
  title: string
  description: React.ReactNode
  children?: React.ReactNode
  actions: ModalAction[]
  open: boolean
  onClose(): void
}

const actionVariant = (variant?: ModalAction['variant']) => {
  if (variant === 'positive') return 'primary' as const
  if (variant === 'negative') return 'danger' as const
  return 'ghost' as const
}

const Modal = ({
  title,
  description,
  children,
  actions,
  open,
  onClose,
}: ModalProps) => {
  const actionElms = actions.map(x => (
    <Button
      key={x.key}
      onClick={e => x.onClick(e)}
      variant={actionVariant(x.variant)}
      disabled={x.disabled}
    >
      {x.label}
    </Button>
  ))

  return (
    <Dialog
      open={open}
      onClose={onClose}
      className="fixed z-40 inset-0 overflow-y-auto"
    >
      <div className="flex items-center justify-center min-h-screen px-4 py-6">
        <Dialog.Overlay className="fixed inset-0 bg-black/50" />

        <div className="relative w-full max-w-lg rounded-2xl border border-gray-200 bg-white shadow-xl dark:border-dark-border dark:bg-dark-bg2">
          <div className="p-5">
            <Dialog.Title className="text-base font-semibold tracking-tight text-gray-900 dark:text-dark-text">
              {title}
            </Dialog.Title>
            <Dialog.Description className="mt-2 text-sm leading-relaxed text-gray-600 dark:text-gray-300">
              {description}
            </Dialog.Description>

            {children && <div className="mt-4">{children}</div>}
          </div>

          <div className="flex justify-end gap-2 rounded-b-2xl border-t border-gray-200 bg-gray-50 px-5 py-3 dark:border-dark-border dark:bg-dark-bg">
            {actionElms}
          </div>
        </div>
      </div>
    </Dialog>
  )
}

export default Modal
