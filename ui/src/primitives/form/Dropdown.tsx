import classNames from 'classnames'
import React from 'react'
import styled from 'styled-components'

const DropdownStyledSelect = styled.select`
  appearance: none;

  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='9px' height='5px' viewBox='0 0 9 5'%3E%3Cpolygon fill='%2378716c' points='0 0 8.36137659 0 4.1806883 4.1806883'%3E%3C/polygon%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: center right 12px;
`

export type DropdownItem = {
  value: string
  label: string
}

type DropdownProps = React.SelectHTMLAttributes<HTMLSelectElement> & {
  items: DropdownItem[]
  selected?: string
  setSelected(value: string): void
  className?: string
}

const Dropdown = ({
  items,
  selected,
  setSelected,
  className,
  ...otherProps
}: DropdownProps) => {
  const onChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    setSelected(e.target.value)
    otherProps.onChange && otherProps.onChange(e)
  }

  const options = items.map(({ value, label }) => (
    <option key={value} value={value}>
      {label}
    </option>
  ))

  return (
    <DropdownStyledSelect
      className={classNames(
        'bg-white px-3 py-2 pr-8 rounded-lg border border-gray-300 text-sm text-gray-900 hover:bg-gray-50 focus:outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-400 focus:ring-opacity-50 transition-colors disabled:bg-gray-100 disabled:text-gray-500 disabled:cursor-not-allowed',
        'dark:bg-dark-input-bg dark:border-dark-input-border dark:text-dark-input-text dark:hover:bg-dark-bg dark:disabled:bg-dark-bg',
        className
      )}
      value={selected}
      onChange={onChange}
      {...otherProps}
    >
      {options}
    </DropdownStyledSelect>
  )
}

export default Dropdown
