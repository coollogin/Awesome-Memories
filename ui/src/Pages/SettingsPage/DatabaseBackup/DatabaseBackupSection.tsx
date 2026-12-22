import React, { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import urlJoin from 'url-join'
import { API_ENDPOINT } from '../../../apolloClient'
import SettingsPanel, { SettingsButton } from '../SettingsPanel'
import Modal from '../../../primitives/Modal'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'

export type DatabaseBackupSectionProps = {
  onReload?: () => void
}

type RestoreSummary = {
  tables: number
  rows: number
  safetyBackup: string
  warnings?: string[]
}

type BackupErrorKey =
  | 'invalid_file'
  | 'too_large'
  | 'busy'
  | 'scanner_active'
  | 'unauthorized'
  | 'forbidden'
  | 'unavailable'
  | 'failed'
  | 'export_failed'
  | 'network'

const errorKeyFor = (
  status: number | null,
  code: string | undefined,
  context: 'export' | 'restore' = 'restore'
): BackupErrorKey => {
  if (context === 'export') {
    if (status === 401) return 'unauthorized'
    if (status === 403) return 'forbidden'
    if (status === 409 || code === 'busy') return 'busy'
    if (status === 503 || code === 'maintenance') return 'unavailable'
    if (code === 'invalid_archive') return 'invalid_file'
    return 'export_failed'
  }

  if (status === 401) return 'unauthorized'
  if (status === 403) return 'forbidden'
  if (status === 413 || code === 'file_too_large') return 'too_large'
  if (status === 503 || code === 'maintenance') return 'unavailable'
  if (status === 409 && code === 'scanner_active') return 'scanner_active'
  if (status === 409 || code === 'busy') return 'busy'
  if (status === 400 || code === 'invalid_archive') return 'invalid_file'
  return 'failed'
}

export const parseBackupFilename = (header: string | null): string | null => {
  if (!header) return null
  const match = /filename\*?=(?:UTF-8''|")?([^";]+)"?/i.exec(header)
  if (!match) return null

  let filename = match[1].trim().replace(/^"|"$/g, '')
  try {
    filename = decodeURIComponent(filename)
  } catch {
    return null
  }

  if (
    !filename ||
    filename.includes('/') ||
    filename.includes('\\') ||
    filename.includes('..') ||
    !/^[A-Za-z0-9._-]+$/.test(filename)
  ) {
    return null
  }
  return filename
}

const readErrorCode = async (
  response: Response
): Promise<string | undefined> => {
  try {
    const body = (await response.json()) as { code?: unknown }
    return typeof body.code === 'string' ? body.code : undefined
  } catch {
    return undefined
  }
}

const saveBlob = (blob: Blob, filename: string) => {
  const objectUrl = URL.createObjectURL(blob)
  try {
    const anchor = document.createElement('a')
    anchor.href = objectUrl
    anchor.download = filename
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

const DatabaseBackupSection: React.FC<DatabaseBackupSectionProps> = ({
  onReload,
}) => {
  const { t } = useTranslation()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [exporting, setExporting] = useState(false)
  const [exportErrorKey, setExportErrorKey] = useState<BackupErrorKey | null>(
    null
  )
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [showConfirm, setShowConfirm] = useState(false)
  const [confirmed, setConfirmed] = useState(false)
  const [restoring, setRestoring] = useState(false)
  const [restoreErrorKey, setRestoreErrorKey] = useState<BackupErrorKey | null>(
    null
  )
  const [summary, setSummary] = useState<RestoreSummary | null>(null)

  const busy = exporting || restoring
  const translateError = (key: BackupErrorKey) => {
    switch (key) {
      case 'invalid_file':
        return t(
          'database_backup.settings.error_invalid_file',
          'The selected file is not a valid Awesome Memories database backup for this database type.'
        )
      case 'too_large':
        return t(
          'database_backup.settings.error_too_large',
          'The backup file exceeds the maximum allowed size (4 GiB).'
        )
      case 'busy':
        return t(
          'database_backup.settings.error_busy',
          'Another database backup or restore operation is already in progress.'
        )
      case 'scanner_active':
        return t(
          'database_backup.settings.error_scanner_active',
          'The library scanner is currently running. Wait for scanning to finish and try again.'
        )
      case 'unauthorized':
        return t(
          'database_backup.settings.error_unauthorized',
          'Your session has expired. Sign in again and retry.'
        )
      case 'forbidden':
        return t(
          'database_backup.settings.error_forbidden',
          'You do not have permission to perform this operation.'
        )
      case 'unavailable':
        return t(
          'database_backup.settings.error_unavailable',
          'The service is temporarily unavailable during database restore. Try again shortly.'
        )
      case 'failed':
        return t(
          'database_backup.settings.error_failed',
          'Could not restore the database. The current database was not changed.'
        )
      case 'export_failed':
        return t(
          'database_backup.settings.error_export_failed',
          'Could not create the database backup. Try again.'
        )
      case 'network':
        return t(
          'database_backup.settings.error_network',
          'Could not reach the server. Check your connection and try again.'
        )
    }
  }

  const handleExport = async () => {
    setExporting(true)
    setExportErrorKey(null)
    try {
      let response: Response
      try {
        response = await fetch(
          urlJoin(API_ENDPOINT, '/admin/database/backup'),
          {
            method: 'GET',
            credentials: 'include',
            headers: { 'X-Requested-With': 'XMLHttpRequest' },
          }
        )
      } catch {
        setExportErrorKey('network')
        return
      }

      if (!response.ok) {
        const code = await readErrorCode(response)
        setExportErrorKey(errorKeyFor(response.status, code, 'export'))
        return
      }

      const blob = await response.blob()
      const filename =
        parseBackupFilename(response.headers.get('Content-Disposition')) ??
        'awesome-memories-backup.ambackup'
      saveBlob(blob, filename)
    } catch {
      setExportErrorKey('export_failed')
    } finally {
      setExporting(false)
    }
  }

  const openRestoreConfirm = () => {
    if (!selectedFile || busy) return
    setConfirmed(false)
    setShowConfirm(true)
  }

  const closeRestoreConfirm = () => {
    if (!restoring) setShowConfirm(false)
  }

  const handleRestoreConfirm = async () => {
    if (!selectedFile || !confirmed || restoring) return
    setRestoring(true)
    setRestoreErrorKey(null)
    setSummary(null)
    try {
      const formData = new FormData()
      formData.append('file', selectedFile)

      let response: Response
      try {
        response = await fetch(
          urlJoin(API_ENDPOINT, '/admin/database/restore'),
          {
            method: 'POST',
            credentials: 'include',
            headers: { 'X-Requested-With': 'XMLHttpRequest' },
            body: formData,
          }
        )
      } catch {
        setRestoreErrorKey('network')
        setShowConfirm(false)
        return
      }

      if (!response.ok) {
        const code = await readErrorCode(response)
        setRestoreErrorKey(errorKeyFor(response.status, code, 'restore'))
        setShowConfirm(false)
        return
      }

      const result = (await response.json()) as RestoreSummary
      setSummary(result)
      setSelectedFile(null)
      setConfirmed(false)
      setShowConfirm(false)
      if (fileInputRef.current) fileInputRef.current.value = ''
    } catch {
      setRestoreErrorKey('failed')
      setShowConfirm(false)
    } finally {
      setRestoring(false)
    }
  }

  const handleReload = () => {
    if (onReload) {
      onReload()
    } else {
      window.location.reload()
    }
  }

  return (
    <SettingsPanel
      id="database-backup"
      tone="amber"
      icon={<SettingsSectionIcon name="database-backup" className="h-5 w-5" />}
      title={t('database_backup.settings.title', 'Database backup')}
      description={t(
        'database_backup.settings.description',
        'Export or restore the application database. Only database tables are included; original media files are never changed.'
      )}
    >
      <div className="space-y-4">
        <div className="space-y-1.5 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-3 text-xs leading-relaxed text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
          <p>
            {t(
              'database_backup.settings.warning_sensitive',
              'Backup files contain sensitive data, including users, password hashes, tokens, access rules, and metadata. Store them securely.'
            )}
          </p>
          <p>
            {t(
              'database_backup.settings.warning_restore',
              'Restoring replaces the entire current database and does not touch original media files.'
            )}
          </p>
        </div>

        {exportErrorKey && (
          <div
            role="alert"
            className="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
          >
            {translateError(exportErrorKey)}
          </div>
        )}

        {restoreErrorKey && (
          <div
            role="alert"
            className="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
          >
            {translateError(restoreErrorKey)}
          </div>
        )}

        {summary && (
          <div
            role="status"
            className="space-y-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3.5 text-sm text-emerald-900 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-200"
          >
            <p className="font-semibold">
              {t(
                'database_backup.settings.restore_success',
                'Database restored successfully.'
              )}
            </p>
            <dl className="grid gap-2 sm:grid-cols-3">
              <div>
                <dt className="text-xs text-emerald-700 dark:text-emerald-300">
                  {t(
                    'database_backup.settings.summary_tables',
                    'Tables restored'
                  )}
                </dt>
                <dd className="font-semibold">{summary.tables}</dd>
              </div>
              <div>
                <dt className="text-xs text-emerald-700 dark:text-emerald-300">
                  {t('database_backup.settings.summary_rows', 'Rows restored')}
                </dt>
                <dd className="font-semibold">{summary.rows}</dd>
              </div>
              <div className="min-w-0">
                <dt className="text-xs text-emerald-700 dark:text-emerald-300">
                  {t(
                    'database_backup.settings.summary_safety_backup',
                    'Safety backup file'
                  )}
                </dt>
                <dd className="break-all font-mono text-xs font-semibold">
                  {summary.safetyBackup}
                </dd>
              </div>
            </dl>
            {summary.warnings?.includes('runtime_refresh_failed') && (
              <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
                {t(
                  'database_backup.settings.warning_runtime_refresh_failed',
                  'The database was restored, but runtime settings could not be refreshed. Reload the page or restart the server.'
                )}
              </p>
            )}
            <SettingsButton variant="primary" size="sm" onClick={handleReload}>
              {t(
                'database_backup.settings.reload_button',
                'Reload page / sign in again'
              )}
            </SettingsButton>
          </div>
        )}

        <div className="rounded-xl border border-gray-200 p-4 dark:border-dark-border">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h3 className="text-sm font-semibold text-gray-900 dark:text-dark-text">
                {t('database_backup.settings.export_title', 'Export database')}
              </h3>
              <p className="mt-0.5 text-xs leading-relaxed text-gray-500 dark:text-gray-400">
                {t(
                  'database_backup.settings.export_description',
                  'Download a portable archive of all database tables.'
                )}
              </p>
            </div>
            <SettingsButton
              variant="primary"
              onClick={() => void handleExport()}
              disabled={busy}
            >
              {exporting
                ? t('database_backup.settings.exporting', 'Creating backup…')
                : t(
                    'database_backup.settings.export_button',
                    'Download database backup'
                  )}
            </SettingsButton>
          </div>
        </div>

        <div className="rounded-xl border border-gray-200 p-4 dark:border-dark-border">
          <h3 className="text-sm font-semibold text-gray-900 dark:text-dark-text">
            {t('database_backup.settings.restore_title', 'Restore database')}
          </h3>
          <p className="mt-0.5 text-xs leading-relaxed text-gray-500 dark:text-gray-400">
            {t(
              'database_backup.settings.restore_description',
              'Upload an .ambackup archive to replace the current database. A safety backup is created automatically before restoring.'
            )}
          </p>

          <div className="mt-3 space-y-2">
            <label
              htmlFor="database-backup-file"
              className="block text-xs font-semibold text-gray-700 dark:text-gray-200"
            >
              {t('database_backup.settings.file_label', 'Backup file')}
            </label>
            <div className="flex flex-wrap items-center gap-2 rounded-lg border border-gray-300 bg-white p-1.5 dark:border-dark-border dark:bg-dark-bg">
              <input
                ref={fileInputRef}
                id="database-backup-file"
                type="file"
                accept=".ambackup"
                disabled={busy}
                tabIndex={-1}
                aria-describedby="database-backup-file-name"
                onChange={event =>
                  setSelectedFile(event.target.files?.[0] ?? null)
                }
                className="sr-only"
              />
              <SettingsButton
                variant="subtle"
                size="sm"
                disabled={busy}
                onClick={() => fileInputRef.current?.click()}
              >
                {t(
                  'database_backup.settings.choose_file',
                  'Choose backup file'
                )}
              </SettingsButton>
              <span
                id="database-backup-file-name"
                aria-live="polite"
                title={selectedFile?.name}
                className="min-w-0 flex-1 truncate px-1 text-xs text-gray-500 dark:text-gray-400"
              >
                {selectedFile
                  ? selectedFile.name
                  : t(
                      'database_backup.settings.no_file_selected',
                      'No file selected'
                    )}
              </span>
            </div>
            <p className="text-xs text-gray-500 dark:text-gray-400">
              {t(
                'database_backup.settings.file_hint',
                'Only backups created by this application for the same database type are supported.'
              )}
            </p>
            <div>
              <SettingsButton
                variant="danger"
                onClick={openRestoreConfirm}
                disabled={!selectedFile || busy}
              >
                {t(
                  'database_backup.settings.restore_button',
                  'Restore database'
                )}
              </SettingsButton>
            </div>
          </div>
        </div>
      </div>

      {showConfirm && selectedFile && (
        <Modal
          open={showConfirm}
          onClose={closeRestoreConfirm}
          title={t(
            'database_backup.settings.confirm_title',
            'Replace the current database?'
          )}
          description={t(
            'database_backup.settings.confirm_body',
            'Restoring “{{filename}}” will replace all database tables. Original media files are not changed.',
            { filename: selectedFile.name }
          )}
          actions={[
            {
              key: 'cancel',
              label: t('database_backup.settings.cancel', 'Cancel'),
              disabled: restoring,
              onClick: closeRestoreConfirm,
            },
            {
              key: 'confirm',
              label: restoring
                ? t('database_backup.settings.restoring', 'Restoring database…')
                : t(
                    'database_backup.settings.confirm_action',
                    'Restore and replace database'
                  ),
              variant: 'negative',
              disabled: !confirmed || restoring,
              onClick: () => {
                void handleRestoreConfirm()
              },
            },
          ]}
        >
          <ul className="list-disc space-y-1 pl-5 text-xs leading-relaxed text-gray-600 dark:text-gray-300">
            <li>
              {t(
                'database_backup.settings.confirm_consequence_data',
                'Users, passwords, tokens, access rules, and metadata will be replaced with the backup contents.'
              )}
            </li>
            <li>
              {t(
                'database_backup.settings.confirm_consequence_media',
                'Original media files on disk are not changed.'
              )}
            </li>
            <li>
              {t(
                'database_backup.settings.confirm_consequence_session',
                'You may need to sign in again after restoring.'
              )}
            </li>
          </ul>

          <label className="mt-4 flex items-start gap-2 text-xs font-medium text-gray-700 dark:text-gray-200">
            <input
              type="checkbox"
              checked={confirmed}
              disabled={restoring}
              onChange={event => setConfirmed(event.target.checked)}
              className="mt-0.5 h-4 w-4 rounded border-gray-300 text-red-600 focus:ring-red-400"
            />
            <span>
              {t(
                'database_backup.settings.confirm_checkbox',
                'I understand that the current database will be replaced'
              )}
            </span>
          </label>
        </Modal>
      )}
    </SettingsPanel>
  )
}

export default DatabaseBackupSection
