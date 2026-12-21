import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MockedProvider } from '@apollo/client/testing'
import MediaSidebarMetadata, {
  EXECUTE_MEDIA_METADATA_WRITE_BACK_MUTATION,
  MEDIA_METADATA_QUERY,
  MEDIA_METADATA_WRITE_BACK_PLAN_QUERY,
  MediaMetadataView,
  MediaMetadataWriteBackPlan,
  SET_MEDIA_DESCRIPTION_MUTATION,
  SET_MEDIA_TAGS_MUTATION,
} from './MediaSidebarMetadata'

const baseMetadata = (
  overrides?: Partial<MediaMetadataView>
): MediaMetadataView => ({
  mediaId: '42',
  revision: 2,
  tags: [
    {
      value: 'alpha',
      origin: 'embedded_xmp',
      observedAt: '2026-12-16T10:00:00Z',
    },
  ],
  descriptions: [
    {
      lang: 'en',
      text: 'English description',
      origin: 'embedded_xmp',
      isDefault: false,
      observedAt: '2026-12-16T10:00:00Z',
    },
    {
      lang: 'x-default',
      text: 'Default description',
      origin: 'embedded_xmp',
      isDefault: true,
      observedAt: '2026-12-16T10:00:00Z',
    },
  ],
  conflicts: [],
  description: {
    text: 'English description',
    selectedLang: 'en',
    requestedLang: 'en',
    fallbackUsed: false,
  },
  ...overrides,
})

const metadataResult = (metadata: MediaMetadataView) => ({
  __typename: 'MediaMetadata',
  ...metadata,
})

const queryMock = (
  metadata: MediaMetadataView = baseMetadata(),
  lang: string | null = null
) => ({
  request: {
    query: MEDIA_METADATA_QUERY,
    variables: { mediaId: metadata.mediaId, lang },
  },
  result: {
    data: {
      mediaMetadata: metadataResult(metadata),
    },
  },
})

const writeBackPlan = (
  overrides?: Partial<MediaMetadataWriteBackPlan>
): MediaMetadataWriteBackPlan => ({
  mediaId: '42',
  revision: 2,
  fingerprint: 'fp-1',
  canExecute: true,
  requiresExternalOverwrite: false,
  targets: [{ kind: 'embedded', action: 'update', reason: 'metadata differs' }],
  blockers: [],
  warnings: [
    {
      code: 'embedded_iptc_skipped',
      field: 'iptc',
      lang: '',
      message: 'Embedded IPTC skipped for this format',
    },
  ],
  diff: [
    {
      target: 'embedded',
      field: 'tags',
      lang: '',
      current: 'alpha',
      proposed: 'alpha, beta',
    },
  ],
  ...overrides,
})

const planQueryMock = (
  plan: MediaMetadataWriteBackPlan = writeBackPlan(),
  metadata: MediaMetadataView = baseMetadata()
) => ({
  request: {
    query: MEDIA_METADATA_WRITE_BACK_PLAN_QUERY,
    variables: {
      mediaId: metadata.mediaId,
      expectedRevision: metadata.revision,
    },
  },
  result: { data: { mediaMetadataWriteBackPlan: plan } },
})

const metadataVariables = (overrides?: Record<string, unknown>) => ({
  mediaId: '42',
  lang: null,
  ...overrides,
})

describe('MediaSidebarMetadata', () => {
  test('renders canonical tags and descriptions without edit controls for readers', async () => {
    render(
      <MockedProvider mocks={[queryMock()]} addTypename={false}>
        <MediaSidebarMetadata mediaId="42" canEdit={false} />
      </MockedProvider>
    )

    expect(await screen.findByText('alpha')).toBeInTheDocument()
    expect(screen.getAllByText('English description').length).toBeGreaterThan(0)
    expect(screen.getByLabelText('Description language')).toBeInTheDocument()
    expect(screen.getByText('Selected language: en')).toBeInTheDocument()
    expect(screen.queryByText(/Sync status/)).not.toBeInTheDocument()
    expect(screen.queryByText('in_sync')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Add tag' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Edit description en' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Write to files' })
    ).not.toBeInTheDocument()
  })

  test('defaults description language to Russian and offers preset choices', async () => {
    render(
      <MockedProvider mocks={[queryMock()]} addTypename={false}>
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    const languageSelect = screen.getByLabelText('Language')
    expect(languageSelect).toHaveValue('ru')
    expect(
      Array.from((languageSelect as HTMLSelectElement).options).map(
        option => option.textContent
      )
    ).toEqual([
      'Русский (ru)',
      'Английский (en)',
      'Немецкий (de)',
      'Французский (fr)',
      'Итальянский (it)',
      'Китайский (zh)',
      'По умолчанию (x-default)',
      'Не определён (und)',
    ])
  })

  test('submits tag and description mutations with expected revision', async () => {
    const updatedAfterTags = baseMetadata({
      revision: 3,
      tags: [
        {
          value: 'alpha',
          origin: 'embedded_xmp',
          observedAt: '2026-12-16T10:00:00Z',
        },
        {
          value: 'beta',
          origin: 'user_edit',
          observedAt: '2026-12-16T11:00:00Z',
        },
      ],
    })
    const updatedAfterDescription = baseMetadata({
      revision: 4,
      tags: updatedAfterTags.tags,
      descriptions: [
        ...baseMetadata().descriptions,
        {
          lang: 'de',
          text: 'Deutsch',
          origin: 'user_edit',
          isDefault: false,
          observedAt: '2026-12-16T11:05:00Z',
        },
      ],
    })

    render(
      <MockedProvider
        mocks={[
          queryMock(),
          {
            request: {
              query: SET_MEDIA_TAGS_MUTATION,
              variables: metadataVariables({
                tags: ['alpha', 'beta'],
                expectedRevision: 2,
              }),
            },
            result: {
              data: { setMediaTags: metadataResult(updatedAfterTags) },
            },
          },
          {
            request: {
              query: SET_MEDIA_DESCRIPTION_MUTATION,
              variables: metadataVariables({
                descriptionLang: 'de',
                text: 'Deutsch',
                expectedRevision: 3,
              }),
            },
            result: {
              data: {
                setMediaDescription: metadataResult(updatedAfterDescription),
              },
            },
          },
        ]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')

    fireEvent.change(screen.getByLabelText('New tag'), {
      target: { value: 'beta' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add tag' }))
    expect(await screen.findByText('beta')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Language'), {
      target: { value: 'de' },
    })
    fireEvent.change(screen.getByLabelText('Description text'), {
      target: { value: 'Deutsch' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save description' }))
    expect(await screen.findByText('Deutsch')).toBeInTheDocument()
  })

  test('places the description language select before the description text field', async () => {
    render(
      <MockedProvider mocks={[queryMock()]} addTypename={false}>
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    const languageSelect = screen.getByLabelText('Language')
    const descriptionText = screen.getByLabelText('Description text')
    expect(languageSelect.tagName).toBe('SELECT')
    expect(
      languageSelect.compareDocumentPosition(descriptionText) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  test('keeps a non-preset existing language selectable while editing', async () => {
    const metadata = baseMetadata({
      descriptions: [
        {
          lang: 'en-GB',
          text: 'British description',
          origin: 'embedded_xmp',
          isDefault: true,
          observedAt: '2026-12-16T10:00:00Z',
        },
      ],
      description: {
        text: 'British description',
        selectedLang: 'en-GB',
        requestedLang: 'en-GB',
        fallbackUsed: false,
      },
    })

    render(
      <MockedProvider mocks={[queryMock(metadata)]} addTypename={false}>
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    fireEvent.click(
      screen.getByRole('button', { name: 'Edit description en-GB' })
    )
    const languageSelect = screen.getByLabelText<HTMLSelectElement>('Language')
    expect(languageSelect.value).toBe('en-GB')
    expect(
      Array.from(languageSelect.options).map(option => option.value)
    ).toContain('en-GB')
  })

  test('refetches selected description after editing and switching languages', async () => {
    const updatedDescriptions = baseMetadata().descriptions.map(description =>
      description.lang === 'en'
        ? {
            ...description,
            text: 'Updated English description',
            origin: 'user_edit',
            observedAt: '2026-12-16T11:00:00Z',
          }
        : description
    )
    const updatedAfterDescription = baseMetadata({
      revision: 3,
      descriptions: updatedDescriptions,
      description: {
        text: 'Updated English description',
        selectedLang: 'en',
        requestedLang: '',
        fallbackUsed: false,
      },
    })
    const defaultSelected = baseMetadata({
      revision: 3,
      descriptions: updatedDescriptions,
      description: {
        text: 'Default description',
        selectedLang: 'x-default',
        requestedLang: 'x-default',
        fallbackUsed: false,
      },
    })

    render(
      <MockedProvider
        mocks={[
          queryMock(),
          {
            request: {
              query: SET_MEDIA_DESCRIPTION_MUTATION,
              variables: metadataVariables({
                descriptionLang: 'en',
                text: 'Updated English description',
                expectedRevision: 2,
              }),
            },
            result: {
              data: {
                setMediaDescription: metadataResult(updatedAfterDescription),
              },
            },
          },
          queryMock(defaultSelected, 'x-default'),
          queryMock(updatedAfterDescription, null),
        ]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    fireEvent.click(screen.getByRole('button', { name: 'Edit description en' }))
    fireEvent.change(screen.getByLabelText('Description text'), {
      target: { value: 'Updated English description' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Update description' }))
    await waitFor(() =>
      expect(
        screen
          .getAllByText('Updated English description')
          .filter(node => node.tagName === 'P').length
      ).toBe(2)
    )

    fireEvent.change(screen.getByLabelText('Description language'), {
      target: { value: 'x-default' },
    })
    expect(
      await screen.findByText('Selected language: x-default')
    ).toBeInTheDocument()
    expect(
      screen
        .getAllByText('Updated English description')
        .filter(node => node.tagName === 'P').length
    ).toBe(1)

    fireEvent.change(screen.getByLabelText('Description language'), {
      target: { value: '' },
    })
    expect(await screen.findByText('Selected language: en')).toBeInTheDocument()
    expect(
      screen
        .getAllByText('Updated English description')
        .filter(node => node.tagName === 'P').length
    ).toBe(2)
  })

  test('shows a conflict error when the revision is stale', async () => {
    render(
      <MockedProvider
        mocks={[
          queryMock(),
          {
            request: {
              query: SET_MEDIA_TAGS_MUTATION,
              variables: metadataVariables({
                tags: ['alpha', 'beta'],
                expectedRevision: 2,
              }),
            },
            error: new Error('metadata revision conflict'),
          },
        ]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    fireEvent.change(screen.getByLabelText('New tag'), {
      target: { value: 'beta' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add tag' }))

    expect(
      await screen.findByText(
        'Metadata changed elsewhere. Reload and try again.'
      )
    ).toBeInTheDocument()
  })

  test('TestMetadataWriteBackPlanExecutesWithConfirmations', async () => {
    const inSyncMetadata = baseMetadata({
      revision: 2,
    })

    render(
      <MockedProvider
        mocks={[
          queryMock(),
          planQueryMock(),
          {
            request: {
              query: EXECUTE_MEDIA_METADATA_WRITE_BACK_MUTATION,
              variables: {
                mediaId: '42',
                expectedRevision: 2,
                fingerprint: 'fp-1',
                overwriteExternal: false,
                lang: null,
              },
            },
            result: {
              data: {
                executeMediaMetadataWriteBack: {
                  ledgerId: '7',
                  status: 'succeeded',
                  manifestPath: '/backups/manifest.json',
                  metadata: metadataResult(inSyncMetadata),
                },
              },
            },
          },
        ]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    const saveButton = screen.getByRole('button', {
      name: 'Save description',
    })
    const writeButton = screen.getByRole('button', { name: 'Write to files' })
    expect(writeButton.parentElement).toBe(saveButton.parentElement)
    expect(saveButton.nextElementSibling).toBe(writeButton)
    expect(screen.queryByText(/Sync status/)).not.toBeInTheDocument()

    fireEvent.click(writeButton)

    expect(
      await screen.findByText('embedded: update — metadata differs')
    ).toBeInTheDocument()
    expect(
      screen.getByText('embedded.tags: alpha → alpha, beta')
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        'embedded_iptc_skipped: Embedded IPTC skipped for this format'
      )
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('checkbox', { name: 'Create XMP Sidecar' })
    ).not.toBeInTheDocument()

    const executeButton = screen.getByRole('button', {
      name: 'Execute write-back',
    })
    expect(executeButton).not.toBeDisabled()
    fireEvent.click(executeButton)

    expect(await screen.findByText('Write-back completed')).toBeInTheDocument()
    expect(screen.getByText(/\/backups\/manifest\.json/)).toBeInTheDocument()
    expect(screen.queryByText(/Sync status/)).not.toBeInTheDocument()
  })

  test('TestMetadataWriteBackBlockersDisableExecute', async () => {
    const blockedPlan = writeBackPlan({
      canExecute: false,
      blockers: [
        {
          code: 'duplicate_lang',
          field: 'description',
          lang: 'en',
          message: 'Duplicate description language',
        },
      ],
    })

    render(
      <MockedProvider
        mocks={[queryMock(), planQueryMock(blockedPlan)]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    fireEvent.click(screen.getByRole('button', { name: 'Write to files' }))

    expect(
      await screen.findByText('duplicate_lang: Duplicate description language')
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Execute write-back' })
    ).toBeDisabled()

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(
      screen.queryByRole('button', { name: 'Execute write-back' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('embedded: update — metadata differs')
    ).not.toBeInTheDocument()
  })

  test('TestMetadataWriteBackExecuteErrorShown', async () => {
    render(
      <MockedProvider
        mocks={[
          queryMock(),
          planQueryMock(),
          {
            request: {
              query: EXECUTE_MEDIA_METADATA_WRITE_BACK_MUTATION,
              variables: {
                mediaId: '42',
                expectedRevision: 2,
                fingerprint: 'fp-1',
                overwriteExternal: false,
                lang: null,
              },
            },
            error: new Error('metadata write-back plan is stale'),
          },
        ]}
        addTypename={false}
      >
        <MediaSidebarMetadata mediaId="42" canEdit={true} />
      </MockedProvider>
    )

    await screen.findByText('alpha')
    fireEvent.click(screen.getByRole('button', { name: 'Write to files' }))
    await screen.findByText('embedded: update — metadata differs')
    fireEvent.click(screen.getByRole('button', { name: 'Execute write-back' }))

    const errorMessage = await screen.findByText(
      'metadata write-back plan is stale'
    )
    expect(errorMessage).toHaveAttribute('role', 'alert')
  })
})
