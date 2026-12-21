import styled from 'styled-components'

export const Table = styled.table.attrs({
  className:
    'border border-gray-200 dark:border-dark-border border-separate rounded-lg overflow-hidden bg-white dark:bg-dark-bg2' as string,
})`
  border-spacing: 0;

  & td:not(:last-child),
  & th:not(:last-child) {
    border-right: 1px solid;
    border-color: inherit;
  }

  & tr:first-child td {
    border-top: 1px solid;
    border-color: inherit;
  }

  & td {
    border-bottom: 1px solid;
    border-color: inherit;
  }
`

export const TableHeader = styled.thead.attrs({
  className: 'text-left',
})``

export const TableBody = styled.tbody.attrs({ className: '' as string })``

export const TableFooter = styled.tfoot.attrs({ className: '' as string })``

export const TableRow = styled.tr.attrs({ className: '' as string })``

export const TableCell = styled.td.attrs({
  className:
    'bg-white dark:bg-dark-bg2 px-3 py-2.5 align-top text-sm text-gray-700 dark:text-gray-200' as string,
})``

export const TableHeaderCell = styled.th.attrs({
  className:
    'bg-gray-50 dark:bg-dark-bg px-3 py-2.5 align-top text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400' as string,
})``

export const TableScrollWrapper = styled.div.attrs({
  className: 'block overflow-x-auto whitespace-nowrap' as string,
})``
