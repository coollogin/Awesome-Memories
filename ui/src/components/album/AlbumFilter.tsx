import React, { useId, useState } from 'react'
import { authToken } from '../../helpers/authentication'
import { useTranslation } from 'react-i18next'
import { OrderDirection } from '../../__generated__/globalTypes'
import { MediaOrdering, SetOrderingFn } from '../../hooks/useOrderingParams'
import Checkbox from '../../primitives/form/Checkbox'

import { ReactComponent as SortingIcon } from './icons/sorting.svg'

import Dropdown from '../../primitives/form/Dropdown'
import classNames from 'classnames'

const SortDirectionIcon = ({ direction }: { direction?: OrderDirection }) => {
  const ascending = direction !== OrderDirection.DESC

  return (
    <svg
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      className="h-4 w-4"
      aria-hidden="true"
    >
      <g
        data-testid="sort-arrow-up"
        className={ascending ? undefined : 'opacity-30'}
      >
        <path d="M5.5 13V3.5" />
        <path d="m2.5 6.5 3-3 3 3" />
      </g>
      <g
        data-testid="sort-arrow-down"
        className={ascending ? 'opacity-30' : undefined}
      >
        <path d="M10.5 3v9.5" />
        <path d="m7.5 9.5 3 3 3-3" />
      </g>
    </svg>
  )
}

export type SortingOptionValue = 'date_shot' | 'updated_at' | 'title' | 'type'
export type SortingOption = { value: SortingOptionValue; label: string }

export type FavoriteCheckboxProps = {
  onlyFavorites: boolean
  setOnlyFavorites(favorites: boolean): void
}

export const FavoritesCheckbox = ({
  onlyFavorites,
  setOnlyFavorites,
}: FavoriteCheckboxProps) => {
  const { t } = useTranslation()

  return (
    <Checkbox
      className="flex h-9 items-center rounded-lg border border-gray-300 bg-white px-3 text-sm text-gray-900 transition-colors hover:bg-gray-50 dark:border-dark-input-border dark:bg-dark-input-bg dark:text-dark-input-text dark:hover:bg-dark-bg"
      label={t('album_filter.only_favorites', 'Show only favorites')}
      checked={onlyFavorites}
      onChange={e => setOnlyFavorites(e.target.checked)}
    />
  )
}

type SortingOptionsProps = {
  ordering?: MediaOrdering
  setOrdering?: SetOrderingFn
  items: SortingOption[]
}

const useSortingOptions = (items?: SortingOption[]): SortingOption[] => {
  const { t } = useTranslation()

  return React.useMemo<SortingOption[]>(
    () =>
      items ?? [
        {
          value: 'date_shot',
          label: t('album_filter.sorting_options.date_shot', 'Date shot'),
        },
        {
          value: 'updated_at',
          label: t(
            'album_filter.sorting_options.date_imported',
            'Date imported'
          ),
        },
        {
          value: 'title',
          label: t('album_filter.sorting_options.title', 'Title'),
        },
        {
          value: 'type',
          label: t('album_filter.sorting_options.type', 'Kind'),
        },
      ],
    [items, t]
  )
}

const SortingOptions = ({
  setOrdering,
  ordering,
  items,
}: SortingOptionsProps) => {
  const { t } = useTranslation()

  const changeOrderDirection = () => {
    if (setOrdering && ordering) {
      setOrdering({
        orderDirection:
          ordering.orderDirection === OrderDirection.ASC
            ? OrderDirection.DESC
            : OrderDirection.ASC,
      })
    }
  }

  const changeOrderBy = (value: SortingOptionValue) => {
    if (setOrdering) {
      setOrdering({ orderBy: value })
    }
  }

  return (
    <>
      <Dropdown
        aria-label={t('album_filter.sort_by', 'Sort by')}
        setSelected={changeOrderBy}
        value={ordering?.orderBy || undefined}
        items={items}
        className="h-9"
      />
      <button
        title={t('album_filter.sort_direction', 'Sort direction')}
        aria-label={t('album_filter.sort_direction', 'Sort direction')}
        aria-pressed={ordering?.orderDirection === OrderDirection.DESC}
        className={classNames(
          'inline-flex h-9 w-9 items-center justify-center rounded-lg border border-gray-300 bg-white text-gray-900 transition-colors hover:bg-gray-50 focus:border-blue-400 focus:outline-none focus:ring-2 focus:ring-blue-400 focus:ring-opacity-50',
          'dark:border-dark-input-border dark:bg-dark-input-bg dark:text-dark-input-text dark:hover:bg-dark-bg dark:focus:border-blue-400'
        )}
        onClick={changeOrderDirection}
      >
        <SortDirectionIcon direction={ordering?.orderDirection} />
        <span className="sr-only">
          {ordering?.orderDirection === OrderDirection.ASC
            ? t('album_filter.order_direction.ascending', 'Ascending')
            : t('album_filter.order_direction.descending', 'Descending')}
        </span>
      </button>
    </>
  )
}

type AlbumFilterProps = {
  onlyFavorites: boolean
  setOnlyFavorites?(favorites: boolean): void
  ordering?: MediaOrdering
  setOrdering?: SetOrderingFn
  sortingOptions?: SortingOption[]
  leading?: React.ReactNode
}

const AlbumFilter = ({
  onlyFavorites,
  setOnlyFavorites,
  setOrdering,
  ordering,
  sortingOptions,
  leading,
}: AlbumFilterProps) => {
  const { t } = useTranslation()
  const [sortOpen, setSortOpen] = useState(false)
  const sortPanelId = useId()
  const resolvedSortingOptions = useSortingOptions(sortingOptions)
  const currentSortLabel = resolvedSortingOptions.find(
    option => option.value === ordering?.orderBy
  )?.label
  const hasFilterControls = Boolean(
    (ordering && setOrdering) || (authToken() && setOnlyFavorites)
  )

  return (
    <div className="mb-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        {leading ? <div className="flex items-center">{leading}</div> : null}
        <div
          className="ml-auto flex flex-wrap items-center gap-3"
          data-testid="album-filter-controls"
        >
          {hasFilterControls ? (
            <button
              type="button"
              aria-expanded={sortOpen}
              aria-controls={sortPanelId}
              onClick={() => setSortOpen(open => !open)}
              className={classNames(
                'inline-flex h-9 items-center gap-2 rounded-lg border bg-white px-3 text-sm text-gray-900 transition-colors hover:bg-gray-50 focus:border-blue-400 focus:outline-none focus:ring-2 focus:ring-blue-400 focus:ring-opacity-50',
                'dark:bg-dark-input-bg dark:text-dark-input-text dark:hover:bg-dark-bg dark:focus:border-blue-400',
                sortOpen
                  ? 'border-blue-300 dark:border-blue-500/40'
                  : 'border-gray-300 dark:border-dark-input-border'
              )}
            >
              <SortingIcon className="h-4 w-4" aria-hidden="true" />
              <span>{t('album_filter.sort', 'Sort')}</span>
              {currentSortLabel ? (
                <span className="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {currentSortLabel}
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
                  sortOpen && 'rotate-180'
                )}
              >
                <path d="m6 9 6 6 6-6" />
              </svg>
            </button>
          ) : null}
        </div>
      </div>
      {hasFilterControls && sortOpen ? (
        <div className="mt-3 flex justify-end">
          <div
            id={sortPanelId}
            className="flex max-w-full flex-row flex-wrap items-end gap-3 rounded-xl border border-gray-200 bg-white p-3 shadow-sm dark:border-dark-border dark:bg-dark-bg2"
          >
            {authToken() && setOnlyFavorites ? (
              <FavoritesCheckbox
                onlyFavorites={onlyFavorites}
                setOnlyFavorites={setOnlyFavorites}
              />
            ) : null}
            {ordering && setOrdering ? (
              <SortingOptions
                ordering={ordering}
                setOrdering={setOrdering}
                items={resolvedSortingOptions}
              />
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  )
}

export default AlbumFilter
