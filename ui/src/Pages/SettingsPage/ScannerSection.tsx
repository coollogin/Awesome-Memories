import React, { useEffect, useRef, useState } from 'react'
import { useMutation, gql } from '@apollo/client'
import PeriodicScanner from './PeriodicScanner'
import { ScannerConcurrentWorkers } from './ScannerConcurrentWorkers'
import { useTranslation } from 'react-i18next'
import { scanAllMutation } from './__generated__/scanAllMutation'
import SettingsPanel, { SettingsButton } from './SettingsPanel'
import { SettingsSectionIcon } from '../../components/layout/settingsNavigation'
import { useScannerStatus } from '../../components/scanner/ScannerStatus'
import type { ScannerStatusQueryData } from '../../components/scanner/ScannerStatus'

export { SCANNER_STATUS_QUERY } from '../../components/scanner/ScannerStatus'
export type { ScannerStatusQueryData } from '../../components/scanner/ScannerStatus'

export const SCAN_MUTATION = gql`
  mutation scanAllMutation {
    scanAll {
      success
      message
    }
  }
`

const ScannerSection = () => {
  const { t } = useTranslation()
  const [starting, setStarting] = useState(false)
  const statusAtClick = useRef<ScannerStatusQueryData['scannerStatus']>()
  const { status, error, refetch } = useScannerStatus()
  const [startScanner] = useMutation<scanAllMutation>(SCAN_MUTATION)
  const scanning = Boolean(status?.active) || starting
  const counting = starting && !(status?.active ?? false)
  const showProgress =
    Boolean(status) &&
    ((status?.active ?? false) ||
      ((status?.completed ?? 0) > 0 &&
        (status?.total ?? 0) > 0 &&
        (status?.completed ?? 0) >= (status?.total ?? 0)))
  const filePhase =
    status?.active &&
    status.filesTotal > 0 &&
    (status.filePhase === 'checking' || status.filePhase === 'processing')
      ? status.filePhase
      : null
  const showFileProgress = filePhase !== null
  const fileProgressPercent =
    showFileProgress && status && status.filesTotal > 0
      ? Math.min(
          100,
          Math.round((status.filesCompleted / status.filesTotal) * 100)
        )
      : 0
  const albumProgressPercent =
    status && status.total > 0
      ? Math.min(100, Math.round((status.completed / status.total) * 100))
      : 0
  const currentAlbum =
    status && status.total > 0
      ? Math.min(status.total, status.completed + 1)
      : 0

  useEffect(() => {
    if (!starting || !status) return
    if (status.active) {
      setStarting(false)
      return
    }
    // A scan can finish between polls without ever reporting active.
    const before = statusAtClick.current
    if (
      status.total > 0 &&
      status.completed >= status.total &&
      before &&
      status.total !== before.total
    ) {
      setStarting(false)
    }
  }, [starting, status])

  const handleScan = async () => {
    statusAtClick.current = status
    setStarting(true)
    try {
      await startScanner()
      const result = (await refetch()) as
        | { data?: ScannerStatusQueryData }
        | undefined
      const latest = result?.data?.scannerStatus
      if (!latest || (!latest.active && latest.total === 0)) setStarting(false)
    } catch {
      // Mutation errors are surfaced by Apollo; keep the section usable.
      setStarting(false)
    }
  }

  return (
    <SettingsPanel
      id="scanner"
      tone="emerald"
      icon={<SettingsSectionIcon name="scanner" className="h-5 w-5" />}
      title={t('settings.scanner.title_panel', 'Library scanner')}
      description={t(
        'settings.scanner.description',
        'Will scan all users for new or updated media'
      )}
      action={
        <SettingsButton
          variant="primary"
          size="sm"
          onClick={() => {
            void handleScan()
          }}
          disabled={scanning}
        >
          {scanning && (
            <svg
              className="-ml-0.5 mr-1.5 h-3.5 w-3.5 animate-spin"
              viewBox="0 0 24 24"
              fill="none"
              aria-hidden="true"
            >
              <circle
                className="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                strokeWidth="4"
              />
              <path
                className="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 0 1 8-8v4a4 4 0 0 0-4 4H4z"
              />
            </svg>
          )}
          {scanning
            ? t('settings.scanner.status_scanning_button', 'Scanning…')
            : t('settings.scanner.scan_all_users', 'Scan all users')}
        </SettingsButton>
      }
    >
      {error && (
        <p role="alert" className="mb-3 text-sm text-red-600 dark:text-red-400">
          {t(
            'settings.scanner.status_load_error',
            'Could not load scanner status'
          )}
        </p>
      )}
      {(counting || showProgress) && status && (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3.5 dark:border-emerald-500/30 dark:bg-emerald-500/10"
        >
          {counting ? (
            <>
              <div className="flex items-center gap-2">
                <span
                  aria-hidden="true"
                  className="h-2 w-2 flex-shrink-0 animate-pulse rounded-full bg-emerald-500 dark:bg-emerald-400"
                />
                <p className="text-sm font-semibold text-emerald-900 dark:text-emerald-100">
                  {t(
                    'settings.scanner.status_counting_title',
                    'Counting media files'
                  )}
                </p>
              </div>
              <div
                role="progressbar"
                aria-label={t(
                  'settings.scanner.status_counting_title',
                  'Counting media files'
                )}
                className="relative mt-3 h-2 w-full overflow-hidden rounded-full bg-emerald-200/50 ring-1 ring-inset ring-emerald-300/60 dark:bg-emerald-900/40 dark:ring-emerald-500/30"
              >
                <span
                  aria-hidden="true"
                  className="scanner-progress-shine pointer-events-none absolute inset-y-0 left-0 w-1/2 rounded-full bg-emerald-600/80 dark:bg-emerald-400/80"
                />
              </div>
            </>
          ) : (
            <>
              <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
                <div className="flex items-center gap-2">
                  {scanning ? (
                    <span
                      aria-hidden="true"
                      className="h-2 w-2 flex-shrink-0 animate-pulse rounded-full bg-emerald-500 dark:bg-emerald-400"
                    />
                  ) : (
                    <svg
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={2.5}
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                      className="h-4 w-4 flex-shrink-0 text-emerald-600 dark:text-emerald-400"
                    >
                      <path d="m5 12 5 5L20 7" />
                    </svg>
                  )}
                  <p className="text-sm font-semibold text-emerald-900 dark:text-emerald-100">
                    {showFileProgress
                      ? filePhase === 'checking'
                        ? t(
                            'settings.scanner.status_checking_files_title',
                            'Checking files'
                          )
                        : t(
                            'settings.scanner.status_processing_files_title',
                            'Processing files'
                          )
                      : scanning
                      ? t(
                          'settings.scanner.status_scanning_title',
                          'Scanning in progress'
                        )
                      : t(
                          'settings.scanner.status_complete_title',
                          'Scanning complete'
                        )}
                  </p>
                </div>
                <span className="text-xs font-medium tabular-nums text-emerald-700 dark:text-emerald-300">
                  {showFileProgress
                    ? t(
                        'settings.scanner.status_file_progress',
                        '{{completed}} of {{total}} files',
                        {
                          completed: status.filesCompleted,
                          total: status.filesTotal,
                        }
                      )
                    : t(
                        'settings.scanner.status_progress',
                        '{{completed}} of {{total}} albums',
                        {
                          completed: status.completed,
                          total: status.total,
                        }
                      )}
                </span>
              </div>
              {showFileProgress ? (
                <>
                  <div
                    role="progressbar"
                    aria-label={t(
                      'settings.scanner.status_file_progress_label',
                      'File progress'
                    )}
                    aria-valuemin={0}
                    aria-valuemax={status.filesTotal}
                    aria-valuenow={status.filesCompleted}
                    className="relative mt-3 h-2 w-full overflow-hidden rounded-full bg-emerald-200/50 ring-1 ring-inset ring-emerald-300/60 dark:bg-emerald-900/40 dark:ring-emerald-500/30"
                  >
                    <div
                      className="relative h-full overflow-hidden rounded-full bg-emerald-600 transition-all duration-500 dark:bg-emerald-400"
                      style={{ width: `${fileProgressPercent}%` }}
                    >
                      {scanning && (
                        <span
                          aria-hidden="true"
                          className="scanner-progress-shine pointer-events-none absolute inset-y-0 left-0 w-1/2 bg-gradient-to-r from-transparent via-white/90 to-transparent dark:via-white/60"
                        />
                      )}
                    </div>
                  </div>
                  <div className="mt-4">
                    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                      <p className="text-xs font-semibold text-emerald-900 dark:text-emerald-100">
                        {t(
                          'settings.scanner.status_albums_progress_title',
                          'Album progress'
                        )}
                      </p>
                      <span className="text-xs font-medium tabular-nums text-emerald-700 dark:text-emerald-300">
                        {t(
                          'settings.scanner.status_progress',
                          '{{completed}} of {{total}} albums',
                          {
                            completed: status.completed,
                            total: status.total,
                          }
                        )}
                      </span>
                    </div>
                    <div
                      role="progressbar"
                      aria-label={t(
                        'settings.scanner.status_progress_label',
                        'Scanning progress'
                      )}
                      aria-valuemin={0}
                      aria-valuemax={status.total}
                      aria-valuenow={status.completed}
                      className="relative mt-2 h-2 w-full overflow-hidden rounded-full bg-emerald-200/50 ring-1 ring-inset ring-emerald-300/60 dark:bg-emerald-900/40 dark:ring-emerald-500/30"
                    >
                      <div
                        className="relative h-full overflow-hidden rounded-full bg-emerald-600 transition-all duration-500 dark:bg-emerald-400"
                        style={{ width: `${albumProgressPercent}%` }}
                      >
                        {scanning && (
                          <span
                            aria-hidden="true"
                            className="scanner-progress-shine pointer-events-none absolute inset-y-0 left-0 w-1/2 bg-gradient-to-r from-transparent via-white/90 to-transparent dark:via-white/60"
                          />
                        )}
                      </div>
                    </div>
                  </div>
                </>
              ) : (
                <div
                  role="progressbar"
                  aria-label={t(
                    'settings.scanner.status_progress_label',
                    'Scanning progress'
                  )}
                  aria-valuemin={0}
                  aria-valuemax={status.total}
                  aria-valuenow={status.completed}
                  className="relative mt-3 h-2 w-full overflow-hidden rounded-full bg-emerald-200/50 ring-1 ring-inset ring-emerald-300/60 dark:bg-emerald-900/40 dark:ring-emerald-500/30"
                >
                  <div
                    className="relative h-full overflow-hidden rounded-full bg-emerald-600 transition-all duration-500 dark:bg-emerald-400"
                    style={{ width: `${albumProgressPercent}%` }}
                  >
                    {scanning && (
                      <span
                        aria-hidden="true"
                        className="scanner-progress-shine pointer-events-none absolute inset-y-0 left-0 w-1/2 bg-gradient-to-r from-transparent via-white/90 to-transparent dark:via-white/60"
                      />
                    )}
                  </div>
                </div>
              )}
              <p className="mt-2 text-xs text-emerald-700 dark:text-emerald-300">
                {scanning
                  ? showFileProgress
                    ? t(
                        'settings.scanner.status_file_meta',
                        'Album {{album}} of {{albumTotal}} · {{inProgress}} running · {{waiting}} queued',
                        {
                          album: currentAlbum,
                          albumTotal: status.total,
                          inProgress: status.inProgress,
                          waiting: status.waiting,
                        }
                      )
                    : t(
                        'settings.scanner.status_meta',
                        '{{inProgress}} running · {{waiting}} queued',
                        {
                          inProgress: status.inProgress,
                          waiting: status.waiting,
                        }
                      )
                  : t(
                      'settings.scanner.status_complete_meta',
                      'All queued albums have been processed'
                    )}
              </p>
            </>
          )}
        </div>
      )}
      <PeriodicScanner />
      <ScannerConcurrentWorkers />
    </SettingsPanel>
  )
}

export default ScannerSection
