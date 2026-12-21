import { useQuery } from '@apollo/client'
import classNames from 'classnames'
import gql from 'graphql-tag'
import React, { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import Dropdown, { DropdownItem } from '../../primitives/form/Dropdown'
import { FavoriteCheckboxProps, FavoritesCheckbox } from '../album/AlbumFilter'

import { ReactComponent as DateIcon } from './icons/date.svg'
import { earliestMedia } from './__generated__/earliestMedia'

const EARLIEST_MEDIA_QUERY = gql`
  query earliestMedia {
    myMedia(
      order: { order_by: "date_shot", order_direction: ASC }
      paginate: { limit: 1 }
    ) {
      id
      date
    }
  }
`

const useDateFilterItems = () => {
  const { t } = useTranslation()
  const { data, loading } = useQuery<earliestMedia>(EARLIEST_MEDIA_QUERY)

  return React.useMemo(() => {
    const items: DropdownItem[] = [
      {
        value: 'all',
        label: t('timeline_filter.date.dropdown_all', 'From today'),
      },
    ]

    if (data && data.myMedia.length != 0) {
      const date = new Date(data.myMedia[0].date)
      const currentYear = new Date().getFullYear()
      const earliestYear = date.getFullYear()

      for (let i = currentYear - 1; i >= earliestYear; i--) {
        items.push({
          value: `${i}`,
          label: t(
            'timeline_filter.date.dropdown_year',
            '{{year}} and earlier',
            {
              year: i,
            }
          ),
        })
      }
    }

    return { items, loading }
  }, [data, loading, t])
}

type DateSelectorProps = {
  filterDate: string | null
  setFilterDate(date: string | null): void
  items: DropdownItem[]
  loading: boolean
}

const DateSelector = ({
  filterDate,
  setFilterDate,
  items,
  loading,
}: DateSelectorProps) => {
  const { t } = useTranslation()

  return (
    <fieldset className="inline-flex">
      <legend id="filter_group_date-label" className="sr-only">
        <span>{t('timeline_filter.date.label', 'Date')}</span>
      </legend>
      <div>
        <Dropdown
          aria-labelledby="filter_group_date-label"
          className="h-9"
          setSelected={date =>
            date == 'all' ? setFilterDate(null) : setFilterDate(date)
          }
          value={filterDate || 'all'}
          items={items}
          disabled={loading}
        />
      </div>
    </fieldset>
  )
}

type TimelineFiltersProps = Omit<DateSelectorProps, 'items' | 'loading'> &
  FavoriteCheckboxProps

const TimelineFilters = ({
  onlyFavorites,
  setOnlyFavorites,
  filterDate,
  setFilterDate,
}: TimelineFiltersProps) => {
  const { t } = useTranslation()
  const [filtersOpen, setFiltersOpen] = useState(false)
  const filtersPanelId = useId()
  const { items, loading } = useDateFilterItems()
  const selectedDate = filterDate || 'all'
  const currentDateLabel = items.find(
    item => item.value === selectedDate
  )?.label

  return (
    <div className="mb-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="ml-auto flex flex-wrap items-center gap-3"
          data-testid="timeline-filter-controls"
        >
          <button
            type="button"
            aria-expanded={filtersOpen}
            aria-controls={filtersPanelId}
            onClick={() => setFiltersOpen(open => !open)}
            className={classNames(
              'inline-flex h-9 items-center gap-2 rounded-lg border bg-white px-3 text-sm text-gray-900 transition-colors hover:bg-gray-50 focus:border-blue-400 focus:outline-none focus:ring-2 focus:ring-blue-400 focus:ring-opacity-50',
              'dark:bg-dark-input-bg dark:text-dark-input-text dark:hover:bg-dark-bg dark:focus:border-blue-400',
              filtersOpen
                ? 'border-blue-300 dark:border-blue-500/40'
                : 'border-gray-300 dark:border-dark-input-border'
            )}
          >
            <DateIcon className="h-4 w-4" aria-hidden="true" />
            <span>{t('timeline_filter.date.label', 'Date')}</span>
            {currentDateLabel ? (
              <span className="text-xs font-medium text-gray-500 dark:text-gray-400">
                {currentDateLabel}
              </span>
            ) : null}
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              strokeLinecap="round"
              strokeLinejoin="round"
              aria-hidden="true"
              className={classNames(
                'h-4 w-4 text-gray-500 transition-transform dark:text-gray-400',
                filtersOpen && 'rotate-180'
              )}
            >
              <path d="m6 9 6 6 6-6" />
            </svg>
          </button>
        </div>
      </div>
      {filtersOpen ? (
        <div className="mt-3 flex justify-end">
          <div
            id={filtersPanelId}
            className="flex max-w-full flex-row flex-wrap items-end gap-3 rounded-xl border border-gray-200 bg-white p-3 shadow-sm dark:border-dark-border dark:bg-dark-bg2"
          >
            <DateSelector
              filterDate={filterDate}
              setFilterDate={setFilterDate}
              items={items}
              loading={loading}
            />
            <FavoritesCheckbox
              onlyFavorites={onlyFavorites}
              setOnlyFavorites={setOnlyFavorites}
            />
          </div>
        </div>
      ) : null}
    </div>
  )
}

export default TimelineFilters
