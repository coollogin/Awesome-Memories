import React from 'react'
import classNames from 'classnames'

export type ButtonVariant = 'primary' | 'ghost' | 'danger' | 'subtle'
export type ButtonSize = 'sm' | 'md'

const buttonVariantClasses: Record<ButtonVariant, string> = {
  primary:
    'border-transparent bg-blue-600 text-white shadow-sm hover:bg-blue-700 focus-visible:ring-blue-400 dark:bg-blue-600 dark:hover:bg-blue-500',
  ghost:
    'border-gray-300 bg-transparent text-gray-700 hover:bg-gray-50 focus-visible:ring-blue-400 dark:border-dark-border dark:text-gray-200 dark:hover:bg-dark-bg',
  danger:
    'border-gray-300 bg-transparent text-red-600 hover:border-red-400 hover:bg-red-50 focus-visible:ring-red-300 dark:border-dark-border dark:text-red-400 dark:hover:border-red-500/30 dark:hover:bg-red-500/10',
  subtle:
    'border-transparent bg-gray-100 text-gray-700 hover:bg-gray-200 focus-visible:ring-blue-400 dark:bg-dark-bg dark:text-gray-200 dark:hover:bg-dark-border',
}

const buttonSizeClasses: Record<ButtonSize, string> = {
  sm: 'h-8 gap-1.5 px-2.5 text-xs',
  md: 'h-9 gap-2 px-3.5 text-sm',
}

export const buttonClass = (
  variant: ButtonVariant = 'ghost',
  size: ButtonSize = 'md',
  className?: string
) =>
  classNames(
    'inline-flex items-center justify-center whitespace-nowrap rounded-lg border font-semibold outline-none transition-colors focus-visible:ring-2 disabled:cursor-not-allowed disabled:opacity-50',
    buttonVariantClasses[variant],
    buttonSizeClasses[size],
    className
  )

export type ButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant
  size?: ButtonSize
  className?: string
  type?: 'button' | 'submit' | 'reset'
}

export const Button = ({
  variant = 'ghost',
  size = 'md',
  className,
  type = 'button',
  ...props
}: ButtonProps) => (
  <button
    type={type}
    className={buttonClass(variant, size, className)}
    {...props}
  />
)

const iconButtonClass = (danger?: boolean) =>
  classNames(
    'inline-flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg border outline-none transition-colors focus-visible:ring-2 disabled:cursor-not-allowed disabled:opacity-40',
    danger
      ? 'border-transparent text-gray-500 hover:border-red-200 hover:bg-red-50 hover:text-red-600 focus-visible:ring-red-300 dark:text-gray-400 dark:hover:border-red-500/30 dark:hover:bg-red-500/10 dark:hover:text-red-400'
      : 'border-transparent text-gray-500 hover:border-gray-200 hover:bg-gray-100 hover:text-gray-800 focus-visible:ring-blue-400 dark:text-gray-400 dark:hover:border-dark-border dark:hover:bg-dark-bg dark:hover:text-gray-200'
  )

export type IconButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  danger?: boolean
  className?: string
  type?: 'button' | 'submit' | 'reset'
}

export const IconButton = ({
  danger,
  className,
  type = 'button',
  ...props
}: IconButtonProps) => (
  <button
    type={type}
    className={classNames(iconButtonClass(danger), className)}
    {...props}
  />
)
