import styled from 'styled-components'

const Table = styled.table.attrs({ className: 'table-fixed w-full' })``

const Head = styled.thead.attrs({
  className: 'bg-gray-50 dark:bg-dark-bg',
})``

const HeadRow = styled.tr.attrs({
  className:
    'text-left text-[11px] font-semibold uppercase tracking-wider text-gray-500 border-b border-gray-200 dark:border-dark-border dark:text-gray-400',
})``

const Row = styled.tr.attrs({
  className:
    'cursor-pointer border-b border-gray-100 text-sm text-gray-900 outline-none transition-colors last:border-0 hover:bg-gray-50 focus:bg-gray-50 dark:border-dark-border dark:text-dark-text dark:hover:bg-dark-bg dark:focus:bg-dark-bg',
})``

export default {
  Table,
  Head,
  HeadRow,
  Row,
}
