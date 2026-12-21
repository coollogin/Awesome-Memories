import { gql, useLazyQuery, useMutation, useQuery } from '@apollo/client'
import React, { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import Checkbox from '../../../primitives/form/Checkbox'
import { TextField } from '../../../primitives/form/Input'
import { SettingsButton } from '../../../Pages/SettingsPage/SettingsPanel'
import { SidebarSection } from '../SidebarComponents'

export interface MediaMetadataTag {
  value: string
  origin: string
  observedAt: string
}

export interface MediaMetadataDescription {
  lang: string
  text: string
  origin: string
  isDefault: boolean
  observedAt: string
}

export interface MediaMetadataConflict {
  field: string
  lang: string
  reason: string
}

export interface SelectedMediaDescription {
  text: string
  selectedLang: string
  requestedLang: string
  fallbackUsed: boolean
}

export interface MediaMetadataView {
  mediaId: string
  revision: number
  tags: MediaMetadataTag[]
  descriptions: MediaMetadataDescription[]
  conflicts: MediaMetadataConflict[]
  description: SelectedMediaDescription
}

export interface MediaMetadataQueryData {
  mediaMetadata: MediaMetadataView
}

export interface MediaMetadataQueryVariables {
  mediaId: string
  lang: string | null
}

export interface SetMediaTagsMutationVariables {
  mediaId: string
  tags: string[]
  expectedRevision: number
  lang: string | null
}

export interface SetMediaDescriptionMutationVariables {
  mediaId: string
  descriptionLang: string
  text: string
  expectedRevision: number
  lang: string | null
}

export interface DeleteMediaDescriptionMutationVariables {
  mediaId: string
  descriptionLang: string
  expectedRevision: number
  lang: string | null
}

export interface SetMediaDefaultDescriptionMutationVariables {
  mediaId: string
  descriptionLang: string
  expectedRevision: number
  lang: string | null
}

export interface MediaMetadataMutationData {
  mediaMetadata?: MediaMetadataView
  setMediaTags?: MediaMetadataView
  setMediaDescription?: MediaMetadataView
  deleteMediaDescription?: MediaMetadataView
  setMediaDefaultDescription?: MediaMetadataView
}

export interface MediaMetadataWriteBackTarget {
  kind: string
  action: string
  reason: string
}

export interface MediaMetadataWriteBackIssue {
  code: string
  field: string
  lang: string
  message: string
}

export interface MediaMetadataWriteBackDiff {
  target: string
  field: string
  lang: string
  current: string
  proposed: string
}

export interface MediaMetadataWriteBackPlan {
  mediaId: string
  revision: number
  fingerprint: string
  canExecute: boolean
  requiresExternalOverwrite: boolean
  targets: MediaMetadataWriteBackTarget[]
  blockers: MediaMetadataWriteBackIssue[]
  warnings: MediaMetadataWriteBackIssue[]
  diff: MediaMetadataWriteBackDiff[]
}

export interface MediaMetadataWriteBackResult {
  ledgerId: string
  status: string
  manifestPath: string
  metadata: MediaMetadataView
}

export interface MediaMetadataWriteBackPlanQueryData {
  mediaMetadataWriteBackPlan: MediaMetadataWriteBackPlan
}

export interface MediaMetadataWriteBackPlanQueryVariables {
  mediaId: string
  expectedRevision: number
}

export interface ExecuteMediaMetadataWriteBackMutationVariables {
  mediaId: string
  expectedRevision: number
  fingerprint: string
  overwriteExternal: boolean
  lang: string | null
}

const MEDIA_METADATA_FIELDS = gql`
  fragment MediaMetadataFields on MediaMetadata {
    mediaId
    revision
    tags {
      value
      origin
      observedAt
    }
    descriptions {
      lang
      text
      origin
      isDefault
      observedAt
    }
    conflicts {
      field
      lang
      reason
    }
    description(lang: $lang) {
      text
      selectedLang
      requestedLang
      fallbackUsed
    }
  }
`

export const MEDIA_METADATA_QUERY = gql`
  query mediaMetadataQuery($mediaId: ID!, $lang: String) {
    mediaMetadata(mediaId: $mediaId) {
      ...MediaMetadataFields
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

export const SET_MEDIA_TAGS_MUTATION = gql`
  mutation setMediaTagsMutation(
    $mediaId: ID!
    $tags: [String!]!
    $expectedRevision: Int!
    $lang: String
  ) {
    setMediaTags(
      mediaId: $mediaId
      tags: $tags
      expectedRevision: $expectedRevision
    ) {
      ...MediaMetadataFields
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

export const SET_MEDIA_DESCRIPTION_MUTATION = gql`
  mutation setMediaDescriptionMutation(
    $mediaId: ID!
    $descriptionLang: String!
    $text: String!
    $expectedRevision: Int!
    $lang: String
  ) {
    setMediaDescription(
      mediaId: $mediaId
      lang: $descriptionLang
      text: $text
      expectedRevision: $expectedRevision
    ) {
      ...MediaMetadataFields
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

export const DELETE_MEDIA_DESCRIPTION_MUTATION = gql`
  mutation deleteMediaDescriptionMutation(
    $mediaId: ID!
    $descriptionLang: String!
    $expectedRevision: Int!
    $lang: String
  ) {
    deleteMediaDescription(
      mediaId: $mediaId
      lang: $descriptionLang
      expectedRevision: $expectedRevision
    ) {
      ...MediaMetadataFields
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

export const SET_MEDIA_DEFAULT_DESCRIPTION_MUTATION = gql`
  mutation setMediaDefaultDescriptionMutation(
    $mediaId: ID!
    $descriptionLang: String!
    $expectedRevision: Int!
    $lang: String
  ) {
    setMediaDefaultDescription(
      mediaId: $mediaId
      lang: $descriptionLang
      expectedRevision: $expectedRevision
    ) {
      ...MediaMetadataFields
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

export const MEDIA_METADATA_WRITE_BACK_PLAN_QUERY = gql`
  query mediaMetadataWriteBackPlanQuery(
    $mediaId: ID!
    $expectedRevision: Int!
  ) {
    mediaMetadataWriteBackPlan(
      mediaId: $mediaId
      expectedRevision: $expectedRevision
    ) {
      mediaId
      revision
      fingerprint
      canExecute
      requiresExternalOverwrite
      targets {
        kind
        action
        reason
      }
      blockers {
        code
        field
        lang
        message
      }
      warnings {
        code
        field
        lang
        message
      }
      diff {
        target
        field
        lang
        current
        proposed
      }
    }
  }
`

export const EXECUTE_MEDIA_METADATA_WRITE_BACK_MUTATION = gql`
  mutation executeMediaMetadataWriteBackMutation(
    $mediaId: ID!
    $expectedRevision: Int!
    $fingerprint: String!
    $overwriteExternal: Boolean!
    $lang: String
  ) {
    executeMediaMetadataWriteBack(
      mediaId: $mediaId
      expectedRevision: $expectedRevision
      fingerprint: $fingerprint
      overwriteExternal: $overwriteExternal
    ) {
      ledgerId
      status
      manifestPath
      metadata {
        ...MediaMetadataFields
      }
    }
  }
  ${MEDIA_METADATA_FIELDS}
`

const DESCRIPTION_LANGUAGE_OPTIONS = [
  { value: 'ru', label: 'Русский (ru)' },
  { value: 'en', label: 'Английский (en)' },
  { value: 'de', label: 'Немецкий (de)' },
  { value: 'fr', label: 'Французский (fr)' },
  { value: 'it', label: 'Итальянский (it)' },
  { value: 'zh', label: 'Китайский (zh)' },
  { value: 'x-default', label: 'По умолчанию (x-default)' },
  { value: 'und', label: 'Не определён (und)' },
]

type MediaSidebarMetadataProps = {
  mediaId: string
  canEdit: boolean
}

const errorMessage = (
  error: Error | undefined,
  conflictText: string
): string => {
  if (!error) return ''
  if (error.message.includes('metadata revision conflict')) return conflictText
  return error.message
}

const MediaSidebarMetadata = ({
  mediaId,
  canEdit,
}: MediaSidebarMetadataProps) => {
  const { t } = useTranslation()
  const [selectedLang, setSelectedLang] = useState('')
  const [metadataOverride, setMetadataOverride] =
    useState<MediaMetadataView | null>(null)
  const [newTag, setNewTag] = useState('')
  const [descriptionLang, setDescriptionLang] = useState('ru')
  const [descriptionText, setDescriptionText] = useState('')
  const [editingLang, setEditingLang] = useState<string | null>(null)
  const [actionError, setActionError] = useState('')
  const [writeBackOpen, setWriteBackOpen] = useState(false)
  const [writeBackPlan, setWriteBackPlan] =
    useState<MediaMetadataWriteBackPlan | null>(null)
  const [writeBackError, setWriteBackError] = useState('')
  const [writeBackSuccess, setWriteBackSuccess] = useState<{
    status: string
    manifestPath: string
  } | null>(null)
  const [confirmExternal, setConfirmExternal] = useState(false)

  const { data, loading, error } = useQuery<
    MediaMetadataQueryData,
    MediaMetadataQueryVariables
  >(MEDIA_METADATA_QUERY, {
    variables: { mediaId, lang: selectedLang || null },
    fetchPolicy: 'network-only',
  })

  useEffect(() => {
    setMetadataOverride(null)
  }, [selectedLang])

  const conflictText = t(
    'sidebar.metadata.revision_conflict',
    'Metadata changed elsewhere. Reload and try again.'
  )

  const onMutationError = (mutationError: Error) => {
    setActionError(errorMessage(mutationError, conflictText))
  }

  const onMetadataUpdated = (updated?: MediaMetadataView | null) => {
    if (updated) setMetadataOverride(updated)
    setActionError('')
  }

  const [setTags] = useMutation<
    { setMediaTags: MediaMetadataView },
    SetMediaTagsMutationVariables
  >(SET_MEDIA_TAGS_MUTATION, {
    onCompleted: result => onMetadataUpdated(result.setMediaTags),
    onError: onMutationError,
  })
  const [setDescription] = useMutation<
    { setMediaDescription: MediaMetadataView },
    SetMediaDescriptionMutationVariables
  >(SET_MEDIA_DESCRIPTION_MUTATION, {
    onCompleted: result => onMetadataUpdated(result.setMediaDescription),
    onError: onMutationError,
  })
  const [deleteDescription] = useMutation<
    { deleteMediaDescription: MediaMetadataView },
    DeleteMediaDescriptionMutationVariables
  >(DELETE_MEDIA_DESCRIPTION_MUTATION, {
    onCompleted: result => onMetadataUpdated(result.deleteMediaDescription),
    onError: onMutationError,
  })
  const [setDefaultDescription] = useMutation<
    { setMediaDefaultDescription: MediaMetadataView },
    SetMediaDefaultDescriptionMutationVariables
  >(SET_MEDIA_DEFAULT_DESCRIPTION_MUTATION, {
    onCompleted: result => onMetadataUpdated(result.setMediaDefaultDescription),
    onError: onMutationError,
  })

  const [
    loadWriteBackPlan,
    {
      loading: writeBackPlanLoading,
      error: writeBackPlanQueryError,
      data: writeBackPlanData,
    },
  ] = useLazyQuery<
    MediaMetadataWriteBackPlanQueryData,
    MediaMetadataWriteBackPlanQueryVariables
  >(MEDIA_METADATA_WRITE_BACK_PLAN_QUERY, {
    fetchPolicy: 'network-only',
  })

  useEffect(() => {
    const loadedPlan = writeBackPlanData?.mediaMetadataWriteBackPlan
    if (!loadedPlan) return
    setWriteBackPlan(loadedPlan)
    setConfirmExternal(false)
    setWriteBackError('')
    setWriteBackSuccess(null)
  }, [writeBackPlanData])

  const [executeWriteBack, { loading: writeBackExecuting }] = useMutation<
    { executeMediaMetadataWriteBack: MediaMetadataWriteBackResult },
    ExecuteMediaMetadataWriteBackMutationVariables
  >(EXECUTE_MEDIA_METADATA_WRITE_BACK_MUTATION, {
    onCompleted: result => {
      const writeBackResult = result.executeMediaMetadataWriteBack
      if (writeBackResult.metadata) {
        onMetadataUpdated(writeBackResult.metadata)
      }
      setWriteBackSuccess({
        status: writeBackResult.status,
        manifestPath: writeBackResult.manifestPath,
      })
      setWriteBackPlan(null)
      setWriteBackOpen(false)
      setConfirmExternal(false)
      setWriteBackError('')
    },
    onError: mutationError => {
      setWriteBackError(errorMessage(mutationError, conflictText))
    },
  })

  if (loading && !data) {
    return (
      <SidebarSection
        id="sidebar-media-metadata"
        title={t('sidebar.metadata.title', 'Metadata')}
        icon="metadata"
        tone="emerald"
      >
        <p className="text-sm text-gray-500 dark:text-gray-400">
          {t('sidebar.metadata.loading', 'Loading metadata...')}
        </p>
      </SidebarSection>
    )
  }

  if (error) {
    return (
      <SidebarSection
        id="sidebar-media-metadata"
        title={t('sidebar.metadata.title', 'Metadata')}
        icon="metadata"
        tone="emerald"
      >
        <p role="alert" className="text-sm text-red-700 dark:text-red-400">
          {error.message}
        </p>
      </SidebarSection>
    )
  }

  const metadata = metadataOverride ?? data?.mediaMetadata
  if (!metadata) return null

  const selectedDescription = metadata.description
  const tags = metadata.tags.map(tag => tag.value)

  const openWriteBackPlan = () => {
    if (!canEdit) return
    setWriteBackOpen(true)
    setWriteBackPlan(null)
    setWriteBackError('')
    setWriteBackSuccess(null)
    setConfirmExternal(false)
    loadWriteBackPlan({
      variables: {
        mediaId,
        expectedRevision: metadata.revision,
      },
    })
  }

  const cancelWriteBack = () => {
    setWriteBackOpen(false)
    setWriteBackPlan(null)
    setWriteBackError('')
    setConfirmExternal(false)
  }

  const confirmWriteBack = () => {
    if (!writeBackPlan || !canEdit || !writeBackPlan.canExecute) return
    setWriteBackError('')
    executeWriteBack({
      variables: {
        mediaId,
        expectedRevision: writeBackPlan.revision,
        fingerprint: writeBackPlan.fingerprint,
        overwriteExternal:
          writeBackPlan.requiresExternalOverwrite && confirmExternal,
        lang: selectedLang || null,
      },
    }).catch(() => undefined)
  }

  const submitTags = (nextTags: string[]) => {
    if (!canEdit) return
    setActionError('')
    setTags({
      variables: {
        mediaId,
        tags: nextTags,
        expectedRevision: metadata.revision,
        lang: selectedLang || null,
      },
    }).catch(() => undefined)
  }

  const addTag = () => {
    const trimmed = newTag.trim()
    if (!trimmed) return
    submitTags([...tags, trimmed])
    setNewTag('')
  }

  const saveDescription = () => {
    if (!canEdit) return
    setActionError('')
    setDescription({
      variables: {
        mediaId,
        descriptionLang: descriptionLang.trim(),
        text: descriptionText,
        expectedRevision: metadata.revision,
        lang: selectedLang || null,
      },
    }).catch(() => undefined)
  }

  const removeDescription = (lang: string) => {
    if (!canEdit) return
    setActionError('')
    deleteDescription({
      variables: {
        mediaId,
        descriptionLang: lang,
        expectedRevision: metadata.revision,
        lang: selectedLang || null,
      },
    }).catch(() => undefined)
  }

  const makeDefault = (lang: string) => {
    if (!canEdit) return
    setActionError('')
    setDefaultDescription({
      variables: {
        mediaId,
        descriptionLang: lang,
        expectedRevision: metadata.revision,
        lang: selectedLang || null,
      },
    }).catch(() => undefined)
  }

  const startEditing = (description: MediaMetadataDescription) => {
    setEditingLang(description.lang)
    setDescriptionLang(description.lang)
    setDescriptionText(description.text)
  }

  return (
    <SidebarSection
      id="sidebar-media-metadata"
      title={t('sidebar.metadata.title', 'Metadata')}
      icon="metadata"
      tone="emerald"
    >
      <div className="space-y-4">
        {metadata.conflicts.length > 0 && (
          <div
            role="alert"
            className="rounded-xl border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200"
          >
            <div className="font-semibold">
              {t('sidebar.metadata.conflicts', 'Metadata conflicts')}
            </div>
            <ul className="mt-1 list-disc space-y-0.5 pl-5 text-xs">
              {metadata.conflicts.map(conflict => (
                <li
                  key={`${conflict.field}:${conflict.lang}:${conflict.reason}`}
                >
                  {conflict.lang}: {conflict.reason}
                </li>
              ))}
            </ul>
          </div>
        )}

        {actionError && (
          <div role="alert" className="text-sm text-red-700 dark:text-red-400">
            {actionError}
          </div>
        )}

        <div className="border-t border-gray-100 pt-4 dark:border-dark-border">
          <h3 className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
            {t('sidebar.metadata.tags', 'Tags')}
          </h3>
          {metadata.tags.length === 0 ? (
            <div className="text-sm text-gray-500 dark:text-gray-400">
              {t('sidebar.metadata.no_tags', 'No tags')}
            </div>
          ) : (
            <ul className="flex flex-wrap gap-1.5">
              {metadata.tags.map(tag => (
                <li
                  key={tag.value}
                  className="inline-flex items-center gap-1 rounded-full border border-gray-200 bg-gray-50 px-2.5 py-0.5 text-xs font-medium text-gray-700 dark:border-dark-border dark:bg-dark-bg dark:text-gray-200"
                >
                  <span>{tag.value}</span>
                  {canEdit && (
                    <button
                      type="button"
                      aria-label={`${t(
                        'sidebar.metadata.remove_tag',
                        'Remove tag'
                      )} ${tag.value}`}
                      className="ml-0.5 leading-none text-gray-400 hover:text-red-600 dark:hover:text-red-400"
                      onClick={() =>
                        submitTags(tags.filter(value => value !== tag.value))
                      }
                    >
                      ×
                    </button>
                  )}
                </li>
              ))}
            </ul>
          )}
          {canEdit && (
            <div className="mt-3 flex items-end gap-2">
              <TextField
                label={t('sidebar.metadata.new_tag', 'New tag')}
                value={newTag}
                onChange={event => setNewTag(event.target.value)}
                wrapperClassName="flex-1"
              />
              <SettingsButton
                type="button"
                variant="primary"
                size="sm"
                className="flex-shrink-0"
                onClick={addTag}
              >
                {t('sidebar.metadata.add_tag', 'Add tag')}
              </SettingsButton>
            </div>
          )}
        </div>

        <div className="border-t border-gray-100 pt-4 dark:border-dark-border">
          <h3 className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
            {t('sidebar.metadata.description', 'Description')}
          </h3>
          <label
            htmlFor="media-metadata-description-language"
            className="mb-1 block text-xs font-semibold text-gray-700 dark:text-gray-300"
          >
            {t('sidebar.metadata.description_language', 'Description language')}
          </label>
          <select
            id="media-metadata-description-language"
            className="block w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-100 dark:border-dark-input-border dark:bg-dark-input-bg dark:text-gray-100"
            value={selectedLang}
            onChange={event => setSelectedLang(event.target.value)}
          >
            <option value="">
              {t('sidebar.metadata.preferred_language', 'Preferred language')}
            </option>
            {metadata.descriptions.map(description => (
              <option key={description.lang} value={description.lang}>
                {description.lang}
              </option>
            ))}
          </select>
          <p className="mt-2 whitespace-pre-wrap text-sm text-gray-900 dark:text-dark-text">
            {selectedDescription.text}
          </p>
          {selectedDescription.selectedLang && (
            <div className="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {t('sidebar.metadata.selected_language', 'Selected language')}:{' '}
              {selectedDescription.selectedLang}
              {selectedDescription.fallbackUsed && (
                <>
                  {' · '}
                  {t(
                    'sidebar.metadata.fallback_used',
                    'Fallback language used'
                  )}
                </>
              )}
            </div>
          )}
        </div>

        {metadata.descriptions.length > 0 && (
          <ul className="space-y-2">
            {metadata.descriptions.map(description => (
              <li
                key={description.lang}
                className="rounded-xl border border-gray-200 bg-gray-50 p-3 dark:border-dark-border dark:bg-dark-bg"
              >
                <div className="flex items-center gap-2 text-xs font-semibold text-gray-700 dark:text-gray-300">
                  <span>{description.lang}</span>
                  {description.isDefault && (
                    <span className="rounded-full bg-blue-50 px-2 py-0.5 text-[11px] font-semibold text-blue-700 dark:bg-dark-bg2 dark:text-blue-300">
                      {t('sidebar.metadata.default', 'Default')}
                    </span>
                  )}
                </div>
                <p className="mt-1 whitespace-pre-wrap text-sm text-gray-900 dark:text-dark-text">
                  {description.text}
                </p>
                {canEdit && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    <SettingsButton
                      type="button"
                      variant="subtle"
                      size="sm"
                      aria-label={`${t(
                        'sidebar.metadata.edit_description',
                        'Edit description'
                      )} ${description.lang}`}
                      onClick={() => startEditing(description)}
                    >
                      {t('sidebar.metadata.edit', 'Edit')}
                    </SettingsButton>
                    <SettingsButton
                      type="button"
                      variant="danger"
                      size="sm"
                      aria-label={`${t(
                        'sidebar.metadata.delete_description',
                        'Delete description'
                      )} ${description.lang}`}
                      onClick={() => removeDescription(description.lang)}
                    >
                      {t('sidebar.metadata.delete', 'Delete')}
                    </SettingsButton>
                    {!description.isDefault && (
                      <SettingsButton
                        type="button"
                        variant="subtle"
                        size="sm"
                        aria-label={`${t(
                          'sidebar.metadata.set_default_description',
                          'Set as default'
                        )} ${description.lang}`}
                        onClick={() => makeDefault(description.lang)}
                      >
                        {t('sidebar.metadata.set_default', 'Set as default')}
                      </SettingsButton>
                    )}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}

        {canEdit && (
          <div className="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-border">
            <div>
              <label
                htmlFor="media-metadata-description-lang"
                className="mb-1 block text-xs font-semibold text-gray-700 dark:text-gray-300"
              >
                {t('sidebar.metadata.description_lang', 'Language')}
              </label>
              <select
                id="media-metadata-description-lang"
                className="block w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-100 dark:border-dark-input-border dark:bg-dark-input-bg dark:text-gray-100"
                value={descriptionLang}
                onChange={event => setDescriptionLang(event.target.value)}
              >
                {!descriptionLang ||
                DESCRIPTION_LANGUAGE_OPTIONS.some(
                  option => option.value === descriptionLang
                ) ? null : (
                  <option value={descriptionLang}>{descriptionLang}</option>
                )}
                {DESCRIPTION_LANGUAGE_OPTIONS.map(option => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label
                htmlFor="media-metadata-description-text"
                className="mb-1 block text-xs font-semibold text-gray-700 dark:text-gray-300"
              >
                {t('sidebar.metadata.description_text', 'Description text')}
              </label>
              <textarea
                id="media-metadata-description-text"
                className="block w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm text-gray-900 outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-100 dark:border-dark-input-border dark:bg-dark-input-bg dark:text-gray-100"
                rows={3}
                value={descriptionText}
                onChange={event => setDescriptionText(event.target.value)}
              />
            </div>
            <div className="flex flex-wrap gap-2">
              <SettingsButton
                type="button"
                variant="primary"
                size="sm"
                onClick={saveDescription}
              >
                {editingLang
                  ? t(
                      'sidebar.metadata.update_description',
                      'Update description'
                    )
                  : t('sidebar.metadata.save_description', 'Save description')}
              </SettingsButton>
              <SettingsButton
                type="button"
                variant="ghost"
                size="sm"
                onClick={openWriteBackPlan}
                disabled={writeBackPlanLoading}
              >
                {t('sidebar.metadata.write_to_files', 'Write to files')}
              </SettingsButton>
            </div>
            {writeBackSuccess && (
              <div
                role="status"
                className="rounded-xl border border-emerald-200 bg-emerald-50 p-3 text-xs text-emerald-900 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-200"
              >
                <div className="font-semibold">
                  {t(
                    'sidebar.metadata.write_back.completed',
                    'Write-back completed'
                  )}
                </div>
                <div className="mt-1">
                  {t('sidebar.metadata.write_back.status', 'Status')}:{' '}
                  {writeBackSuccess.status}
                </div>
                <div className="mt-0.5 break-all">
                  {t('sidebar.metadata.write_back.manifest', 'Manifest')}:{' '}
                  {writeBackSuccess.manifestPath}
                </div>
              </div>
            )}

            {writeBackOpen && writeBackPlanQueryError && (
              <div
                role="alert"
                className="text-sm text-red-700 dark:text-red-400"
              >
                {errorMessage(writeBackPlanQueryError, conflictText)}
              </div>
            )}

            {writeBackError && (
              <div
                role="alert"
                className="text-sm text-red-700 dark:text-red-400"
              >
                {writeBackError}
              </div>
            )}

            {writeBackOpen && writeBackPlan && (
              <div className="space-y-3 rounded-xl border border-gray-200 bg-gray-50 p-3 text-sm dark:border-dark-border dark:bg-dark-bg">
                <div className="text-sm font-semibold text-gray-900 dark:text-dark-text">
                  {t('sidebar.metadata.write_back.title', 'Write-back plan')}
                </div>
                {writeBackPlan.targets.length > 0 && (
                  <div>
                    <div className="mb-1 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
                      {t('sidebar.metadata.write_back.targets', 'Targets')}
                    </div>
                    <ul className="list-disc space-y-0.5 pl-5 text-xs text-gray-700 dark:text-gray-300">
                      {writeBackPlan.targets.map((target, index) => (
                        <li key={`${target.kind}:${target.action}:${index}`}>
                          {`${target.kind}: ${target.action}${
                            target.reason ? ` — ${target.reason}` : ''
                          }`}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
                {writeBackPlan.blockers.length > 0 && (
                  <div
                    role="alert"
                    className="text-xs text-red-700 dark:text-red-400"
                  >
                    <div className="mb-1 text-[11px] font-semibold uppercase tracking-wider">
                      {t('sidebar.metadata.write_back.blockers', 'Blockers')}
                    </div>
                    <ul className="list-disc space-y-0.5 pl-5">
                      {writeBackPlan.blockers.map((blocker, index) => (
                        <li
                          key={`${blocker.code}:${blocker.field}:${blocker.lang}:${index}`}
                        >
                          {`${blocker.code}: ${blocker.message}`}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
                {writeBackPlan.warnings.length > 0 && (
                  <div className="text-xs text-amber-700 dark:text-amber-300">
                    <div className="mb-1 text-[11px] font-semibold uppercase tracking-wider">
                      {t('sidebar.metadata.write_back.warnings', 'Warnings')}
                    </div>
                    <ul className="list-disc space-y-0.5 pl-5">
                      {writeBackPlan.warnings.map((warning, index) => (
                        <li
                          key={`${warning.code}:${warning.field}:${warning.lang}:${index}`}
                        >
                          {`${warning.code}: ${warning.message}`}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
                {writeBackPlan.diff.length > 0 && (
                  <div>
                    <div className="mb-1 text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
                      {t('sidebar.metadata.write_back.changes', 'Changes')}
                    </div>
                    <ul className="list-disc space-y-0.5 pl-5 text-xs text-gray-700 dark:text-gray-300">
                      {writeBackPlan.diff.map((diff, index) => (
                        <li
                          key={`${diff.target}:${diff.field}:${diff.lang}:${index}`}
                        >
                          {`${diff.target}.${diff.field}${
                            diff.lang ? ` (${diff.lang})` : ''
                          }: ${diff.current || '—'} → ${diff.proposed || '—'}`}
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
                {writeBackPlan.requiresExternalOverwrite && (
                  <Checkbox
                    label={t(
                      'sidebar.metadata.write_back.confirm_external',
                      'Overwrite external changes'
                    )}
                    checked={confirmExternal}
                    onChange={event => setConfirmExternal(event.target.checked)}
                  />
                )}
                <div className="flex flex-wrap gap-2">
                  <SettingsButton
                    type="button"
                    variant="primary"
                    size="sm"
                    disabled={
                      !writeBackPlan.canExecute ||
                      (writeBackPlan.requiresExternalOverwrite &&
                        !confirmExternal) ||
                      writeBackExecuting
                    }
                    onClick={confirmWriteBack}
                  >
                    {t(
                      'sidebar.metadata.write_back.execute',
                      'Execute write-back'
                    )}
                  </SettingsButton>
                  <SettingsButton
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={cancelWriteBack}
                  >
                    {t('sidebar.metadata.write_back.cancel', 'Cancel')}
                  </SettingsButton>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </SidebarSection>
  )
}

export default MediaSidebarMetadata
