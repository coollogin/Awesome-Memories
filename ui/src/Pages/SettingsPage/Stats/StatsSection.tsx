import React, { useEffect, useRef } from 'react'
import { useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import SettingsPanel from '../SettingsPanel'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'
import { useScannerStatus } from '../../../components/scanner/ScannerStatus'
import {
  LIBRARY_CATALOG_ESTIMATE_QUERY,
  LIBRARY_STATS_QUERY,
  LibraryCatalogEstimateQueryData,
  LibraryStatsQueryData,
} from './libraryStatsQueries'

type StatTone = 'blue' | 'rose' | 'violet' | 'emerald'

const tileClasses: Record<StatTone, { icon: string; glow: string }> = {
  blue: {
    icon: 'bg-blue-50 text-blue-600 dark:bg-blue-500/15 dark:text-blue-300',
    glow: 'bg-blue-50 dark:bg-blue-500/10',
  },
  rose: {
    icon: 'bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-300',
    glow: 'bg-rose-50 dark:bg-rose-500/10',
  },
  violet: {
    icon: 'bg-violet-50 text-violet-600 dark:bg-violet-500/15 dark:text-violet-300',
    glow: 'bg-violet-50 dark:bg-violet-500/10',
  },
  emerald: {
    icon: 'bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-300',
    glow: 'bg-emerald-50 dark:bg-emerald-500/10',
  },
}

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const StatsSection = () => {
  const { t, i18n } = useTranslation()
  const { status } = useScannerStatus()
  const scanning = Boolean(status?.active)
  const { data, loading, error, refetch } = useQuery<LibraryStatsQueryData>(
    LIBRARY_STATS_QUERY,
    {
      fetchPolicy: 'network-only',
      pollInterval: scanning ? 3000 : 0,
    }
  )
  const {
    data: estimateData,
    loading: estimateLoading,
    error: estimateError,
    refetch: refetchEstimate,
  } = useQuery<LibraryCatalogEstimateQueryData>(
    LIBRARY_CATALOG_ESTIMATE_QUERY,
    { fetchPolicy: 'network-only' }
  )

  const wasScanning = useRef(scanning)
  useEffect(() => {
    if (wasScanning.current && !scanning) {
      void refetch()
      void refetchEstimate()
    }
    wasScanning.current = scanning
  }, [scanning, refetch, refetchEstimate])

  const formatter = (() => {
    try {
      return new Intl.NumberFormat(i18n.language || undefined)
    } catch {
      return new Intl.NumberFormat()
    }
  })()

  const estimateText = estimateLoading
    ? '…'
    : estimateError
    ? '—'
    : formatter.format(estimateData?.libraryCatalogEstimate ?? 0)

  const tiles: {
    key: string
    tone: StatTone
    icon: React.ReactNode
    label: string
    value: number | undefined
    sub: string
  }[] = [
    {
      key: 'photos',
      tone: 'blue',
      icon: <SettingsSectionIcon name="photos" className="h-4 w-4" />,
      label: t('settings.stats.photos', 'Photos'),
      value: data?.libraryStats.photos,
      sub: t('settings.stats.photos_sub', 'in the library'),
    },
    {
      key: 'videos',
      tone: 'rose',
      icon: <SettingsSectionIcon name="videos" className="h-4 w-4" />,
      label: t('settings.stats.videos', 'Videos'),
      value: data?.libraryStats.videos,
      sub: t('settings.stats.videos_sub', 'in the library'),
    },
    {
      key: 'albums',
      tone: 'violet',
      icon: <SettingsSectionIcon name="albums" className="h-4 w-4" />,
      label: t('settings.stats.albums', 'Albums'),
      value: data?.libraryStats.albums,
      sub: t('settings.stats.albums_sub', 'including nested'),
    },
    {
      key: 'users',
      tone: 'emerald',
      icon: <SettingsSectionIcon name="users" className="h-4 w-4" />,
      label: t('settings.stats.users', 'Users'),
      value: data?.libraryStats.users,
      sub: t('settings.stats.users_sub', 'accounts'),
    },
  ]

  return (
    <SettingsPanel
      id="stats"
      tone="emerald"
      icon={<SettingsSectionIcon name="stats" className="h-5 w-5" />}
      title={t('settings.sections.stats', 'Library statistics')}
      description={t(
        'settings.stats.description',
        'Summary of the media library, albums and user accounts.'
      )}
      footer={
        <>
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={2}
            strokeLinecap="round"
            strokeLinejoin="round"
            className="h-3.5 w-3.5 flex-shrink-0 text-gray-400 dark:text-gray-500"
            aria-hidden="true"
          >
            <path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z" />
          </svg>
          <span aria-live="polite">
            {t(
              'settings.stats.catalog_estimate',
              'Approximate number of media files in the catalog - {{files}}',
              { files: estimateText }
            )}
          </span>
        </>
      }
    >
      {error && (
        <p role="alert" className="mb-3 text-sm text-red-600 dark:text-red-400">
          {t('settings.stats.load_error', 'Could not load statistics')}:{' '}
          {errorMessage(error)}
        </p>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {tiles.map(tile => (
          <div
            key={tile.key}
            className="relative flex min-w-0 items-center gap-3 overflow-hidden rounded-xl border border-gray-200 bg-gray-50 px-4 py-3.5 sm:flex-col sm:items-stretch sm:gap-2 dark:border-dark-border dark:bg-dark-bg"
          >
            <span
              aria-hidden="true"
              className={`pointer-events-none absolute -right-8 -top-8 h-24 w-24 rounded-full opacity-70 ${
                tileClasses[tile.tone].glow
              }`}
            />
            <div className="relative z-10 flex items-center gap-2.5 sm:flex-col sm:items-start">
              <span
                className={`flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg ${
                  tileClasses[tile.tone].icon
                }`}
              >
                {tile.icon}
              </span>
              <span className="text-xs font-semibold text-gray-700 dark:text-gray-300">
                {tile.label}
              </span>
            </div>
            <div className="relative z-10 ml-auto text-right sm:ml-0 sm:text-left">
              {loading && tile.value === undefined ? (
                <span
                  className="inline-block h-7 w-14 animate-pulse rounded bg-gray-200 dark:bg-dark-bg2"
                  aria-label={t('settings.stats.loading', 'Loading')}
                />
              ) : (
                <span className="block text-2xl font-bold leading-none tracking-tight text-gray-900 tabular-nums dark:text-dark-text">
                  {formatter.format(tile.value ?? 0)}
                </span>
              )}
              <span className="mt-1 block text-[11px] text-gray-500 dark:text-gray-400">
                {tile.sub}
              </span>
            </div>
          </div>
        ))}
      </div>
    </SettingsPanel>
  )
}

export default StatsSection
