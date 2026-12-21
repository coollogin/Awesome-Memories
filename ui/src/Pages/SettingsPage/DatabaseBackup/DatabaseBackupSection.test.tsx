import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import React from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { API_ENDPOINT } from '../../../apolloClient'
import urlJoin from 'url-join'
import DatabaseBackupSection, {
  parseBackupFilename,
} from './DatabaseBackupSection'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string,
      options?: Record<string, string | number>
    ) => {
      let text = fallback ?? key
      if (options) {
        for (const [optionKey, optionValue] of Object.entries(options)) {
          text = text.replace(`{{${optionKey}}}`, String(optionValue))
        }
      }
      return text
    },
    i18n: { language: 'en' },
  }),
}))

const originalFetch = globalThis.fetch
const originalFormData = globalThis.FormData
const originalFile = globalThis.File
const browserWindow = document.defaultView ?? window

beforeEach(() => {
  globalThis.FormData = browserWindow.FormData
  globalThis.File = browserWindow.File
})

const restoreJsonResponse = (
  status: number,
  body: Record<string, unknown>
): Response =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })

const submitRestore = () => {
  const archive = new File(['content'], 'backup.ambackup')
  fireEvent.change(screen.getByLabelText('Backup file'), {
    target: { files: [archive] },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Restore database' }))
  fireEvent.click(
    screen.getByLabelText(
      'I understand that the current database will be replaced'
    )
  )
  fireEvent.click(
    screen.getByRole('button', { name: 'Restore and replace database' })
  )
}

afterEach(() => {
  globalThis.fetch = originalFetch
  globalThis.FormData = originalFormData
  globalThis.File = originalFile
  vi.restoreAllMocks()
})

describe('DatabaseBackupSection', () => {
  test('export downloads archive with credentials and csrf header', async () => {
    const blob = new Blob(['archive'], {
      type: 'application/octet-stream',
    })
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(blob, {
        status: 200,
        headers: {
          'Content-Disposition':
            'attachment; filename="awesome-memories-backup-20261218-120000.ambackup"',
        },
      })
    )
    vi.stubGlobal('fetch', fetchMock)
    const createObjectURL = vi.fn(() => 'blob:mock-url')
    const revokeObjectURL = vi.fn()
    URL.createObjectURL = createObjectURL
    URL.revokeObjectURL = revokeObjectURL
    const clicked: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement
    ) {
      clicked.push(this.download)
    })

    render(<DatabaseBackupSection />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Download database backup' })
    )

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        urlJoin(API_ENDPOINT, '/admin/database/backup'),
        expect.objectContaining({
          method: 'GET',
          credentials: 'include',
          headers: { 'X-Requested-With': 'XMLHttpRequest' },
        })
      )
    )
    await waitFor(() =>
      expect(clicked).toEqual([
        'awesome-memories-backup-20261218-120000.ambackup',
      ])
    )
    expect(createObjectURL).toHaveBeenCalledWith(blob)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:mock-url')
  })

  test('export shows mapped error and allows retry', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        restoreJsonResponse(409, { code: 'busy', error: 'busy' })
      )
      .mockResolvedValueOnce(
        new Response(new Blob(['archive']), {
          status: 200,
          headers: {
            'Content-Disposition':
              'attachment; filename="awesome-memories-backup-20261218-120000.ambackup"',
          },
        })
      )
    vi.stubGlobal('fetch', fetchMock)
    URL.createObjectURL = vi.fn(() => 'blob:mock-url')
    URL.revokeObjectURL = vi.fn()
    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => undefined)

    render(<DatabaseBackupSection />)
    fireEvent.click(
      screen.getByRole('button', { name: 'Download database backup' })
    )
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Another database backup or restore operation is already in progress.'
    )
    expect(
      screen.getByRole('button', { name: 'Download database backup' })
    ).toBeEnabled()

    fireEvent.click(
      screen.getByRole('button', { name: 'Download database backup' })
    )
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
    await waitFor(() => expect(clickSpy).toHaveBeenCalledTimes(1))
    await waitFor(() =>
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    )
  })

  test('renders styled file picker and shows selected filename', () => {
    render(<DatabaseBackupSection />)
    const input = screen.getByLabelText('Backup file')
    const chooseButton = screen.getByRole('button', {
      name: 'Choose backup file',
    })

    expect(input).toHaveClass('sr-only')
    expect(input.className).not.toContain('file:')
    expect(chooseButton).toHaveClass('rounded-lg')
    expect(screen.getByText('No file selected')).toBeInTheDocument()

    const clickSpy = vi.spyOn(input, 'click')
    fireEvent.click(chooseButton)
    expect(clickSpy).toHaveBeenCalledTimes(1)

    fireEvent.change(input, {
      target: { files: [new File(['content'], 'backup.ambackup')] },
    })
    expect(screen.getByText('backup.ambackup')).toBeInTheDocument()
    expect(screen.queryByText('No file selected')).not.toBeInTheDocument()
  })

  test('restore requires file and checkbox and posts multipart FormData', async () => {
    const archive = new File(['content'], 'backup.ambackup')
    let resolveFetch!: (response: Response) => void
    const fetchMock = vi
      .fn<[RequestInfo | URL, RequestInit], Promise<Response>>()
      .mockReturnValue(
        new Promise<Response>(resolve => {
          resolveFetch = resolve
        })
      )
    vi.stubGlobal('fetch', fetchMock)
    const onReload = vi.fn()
    render(<DatabaseBackupSection onReload={onReload} />)

    expect(
      screen.getByRole('button', { name: 'Restore database' })
    ).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Backup file'), {
      target: { files: [archive] },
    })
    expect(
      screen.getByRole('button', { name: 'Restore database' })
    ).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'Restore database' }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    const confirm = screen.getByRole('button', {
      name: 'Restore and replace database',
    })
    expect(confirm).toBeDisabled()
    fireEvent.click(
      screen.getByLabelText(
        'I understand that the current database will be replaced'
      )
    )
    expect(confirm).toBeEnabled()
    fireEvent.click(confirm)

    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe(urlJoin(API_ENDPOINT, '/admin/database/restore'))
    expect(init.method).toBe('POST')
    expect(init.credentials).toBe('include')
    expect(init.headers).toEqual({ 'X-Requested-With': 'XMLHttpRequest' })
    expect(init.body).toBeInstanceOf(FormData)
    expect((init.body as FormData).get('file')).toBe(archive)

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()

    resolveFetch(
      new Response(
        JSON.stringify({
          tables: 25,
          rows: 80,
          safetyBackup: 'pre-restore-20261218-120000.ambackup',
          warnings: [],
        }),
        {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }
      )
    )
    expect(
      await screen.findByText('Database restored successfully.')
    ).toBeInTheDocument()
    expect(screen.getByText('25')).toBeInTheDocument()
    expect(screen.getByText('80')).toBeInTheDocument()
    expect(
      screen.getByText('pre-restore-20261218-120000.ambackup')
    ).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    fireEvent.click(
      screen.getByRole('button', { name: 'Reload page / sign in again' })
    )
    expect(onReload).toHaveBeenCalledTimes(1)
  })

  test('shows runtime refresh warning after successful restore', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        restoreJsonResponse(200, {
          tables: 25,
          rows: 80,
          safetyBackup: 'pre-restore-20261218-120000.ambackup',
          warnings: ['runtime_refresh_failed'],
        })
      )
    )
    render(<DatabaseBackupSection />)
    submitRestore()

    expect(
      await screen.findByText(
        'The database was restored, but runtime settings could not be refreshed. Reload the page or restart the server.'
      )
    ).toBeInTheDocument()
  })

  test('cancel closes confirmation and leaves file selected for retry', () => {
    render(<DatabaseBackupSection />)
    const archive = new File(['content'], 'backup.ambackup')
    fireEvent.change(screen.getByLabelText('Backup file'), {
      target: { files: [archive] },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Restore database' }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Restore database' })
    ).toBeEnabled()
  })

  test.each([
    [
      400,
      'invalid_archive',
      'The selected file is not a valid Awesome Memories database backup for this database type.',
    ],
    [
      409,
      'scanner_active',
      'The library scanner is currently running. Wait for scanning to finish and try again.',
    ],
    [
      409,
      'busy',
      'Another database backup or restore operation is already in progress.',
    ],
    [
      413,
      'file_too_large',
      'The backup file exceeds the maximum allowed size (4 GiB).',
    ],
    [
      500,
      'restore_failed',
      'Could not restore the database. The current database was not changed.',
    ],
    [
      503,
      'maintenance',
      'The service is temporarily unavailable during database restore. Try again shortly.',
    ],
  ])('maps restore error %i/%s', async (status, code, message) => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(restoreJsonResponse(status, { code }))
    )
    render(<DatabaseBackupSection />)
    submitRestore()

    expect(await screen.findByRole('alert')).toHaveTextContent(message)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Restore database' })
    ).toBeEnabled()
  })

  test('maps network failure during restore', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockRejectedValue(new TypeError('network down'))
    )
    render(<DatabaseBackupSection />)
    submitRestore()

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not reach the server. Check your connection and try again.'
    )
  })

  test('parseBackupFilename rejects traversal and returns safe filename', () => {
    expect(
      parseBackupFilename(
        'attachment; filename="awesome-memories-backup-20261218-120000.ambackup"'
      )
    ).toBe('awesome-memories-backup-20261218-120000.ambackup')
    expect(
      parseBackupFilename('attachment; filename="../evil.ambackup"')
    ).toBeNull()
    expect(parseBackupFilename(null)).toBeNull()
    expect(
      parseBackupFilename('attachment; filename="a/b.ambackup"')
    ).toBeNull()
    expect(parseBackupFilename('inline')).toBeNull()
  })
})
