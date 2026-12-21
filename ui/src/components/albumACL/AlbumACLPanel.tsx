import React, { useMemo, useState } from 'react'
import { useLazyQuery, useMutation, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import Checkbox from '../../primitives/form/Checkbox'
import Dropdown from '../../primitives/form/Dropdown'
import { Button, ButtonGroup, TextField } from '../../primitives/form/Input'
import MessageBox from '../../primitives/form/MessageBox'
import {
  ACL_PRESET_ALLOW,
  ALBUM_ACL_GROUPS_QUERY,
  ALBUM_ACL_QUERY,
  ALBUM_ACL_USERS_QUERY,
  ALBUM_PERMISSIONS,
  AlbumACLEntry,
  AlbumACLGroupsQueryData,
  AlbumACLQueryData,
  AlbumACLQueryVariables,
  AlbumACLUsersQueryData,
  AlbumPermission,
  AclPreset,
  DELETE_ALBUM_ACL_MUTATION,
  DeleteAlbumACLMutationData,
  DeleteAlbumACLMutationVariables,
  EFFECTIVE_ALBUM_PERMISSIONS_QUERY,
  EffectiveAlbumPermissionsQueryData,
  EffectiveAlbumPermissionsQueryVariables,
  SET_ALBUM_ACL_MUTATION,
  SetAlbumACLMutationData,
  SetAlbumACLMutationVariables,
  presetForPermissions,
} from './aclQueries'

type AlbumACLPanelProps = {
  albumId: string
}

type PrincipalKind = 'user' | 'group'

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const AlbumACLPanel = ({ albumId }: AlbumACLPanelProps) => {
  const { t } = useTranslation()

  const [principalKind, setPrincipalKind] = useState<PrincipalKind>('user')
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedGroupId, setSelectedGroupId] = useState('')
  const [preset, setPreset] = useState<AclPreset>('viewer')
  const [allow, setAllow] = useState<AlbumPermission[]>(ACL_PRESET_ALLOW.viewer)
  const [deny, setDeny] = useState<AlbumPermission[]>([])
  const [actionError, setActionError] = useState<string | null>(null)

  const [effectiveUserId, setEffectiveUserId] = useState('')
  const [effectiveError, setEffectiveError] = useState<string | null>(null)

  const { data, loading, error } = useQuery<
    AlbumACLQueryData,
    AlbumACLQueryVariables
  >(ALBUM_ACL_QUERY, { variables: { albumId } })

  const isAdmin = data?.myUser?.admin === true
  const permissions = data?.myAlbumPermissions ?? []
  const isLegacyOwner = permissions.some(
    entry => entry.source === 'legacy_owner'
  )

  const { data: usersData } = useQuery<AlbumACLUsersQueryData>(
    ALBUM_ACL_USERS_QUERY,
    { skip: !isAdmin }
  )
  const users = usersData?.user ?? []

  const { data: groupsData } = useQuery<AlbumACLGroupsQueryData>(
    ALBUM_ACL_GROUPS_QUERY,
    { skip: !isAdmin }
  )
  const groups = groupsData?.groups ?? []

  const refetchQueries = [{ query: ALBUM_ACL_QUERY, variables: { albumId } }]

  const [setRule, { loading: saving }] = useMutation<
    SetAlbumACLMutationData,
    SetAlbumACLMutationVariables
  >(SET_ALBUM_ACL_MUTATION, { refetchQueries })

  const [deleteRule, { loading: deleting }] = useMutation<
    DeleteAlbumACLMutationData,
    DeleteAlbumACLMutationVariables
  >(DELETE_ALBUM_ACL_MUTATION, { refetchQueries })

  const [
    loadEffective,
    {
      data: effectiveData,
      loading: effectiveLoading,
      error: effectiveQueryError,
    },
  ] = useLazyQuery<
    EffectiveAlbumPermissionsQueryData,
    EffectiveAlbumPermissionsQueryVariables
  >(EFFECTIVE_ALBUM_PERMISSIONS_QUERY)

  const permissionLabels = useMemo<Record<AlbumPermission, string>>(
    () => ({
      read: t('album_acl.permissions.read', 'Read'),
      download: t('album_acl.permissions.download', 'Download'),
      write: t('album_acl.permissions.write', 'Write'),
      share: t('album_acl.permissions.share', 'Share'),
      manage: t('album_acl.permissions.manage', 'Manage'),
    }),
    [t]
  )

  const presetItems = useMemo(
    () => [
      { value: 'viewer', label: t('album_acl.presets.viewer', 'Viewer') },
      {
        value: 'viewer_download',
        label: t('album_acl.presets.viewer_download', 'Viewer + Download'),
      },
      { value: 'editor', label: t('album_acl.presets.editor', 'Editor') },
      { value: 'manager', label: t('album_acl.presets.manager', 'Manager') },
      { value: 'custom', label: t('album_acl.presets.custom', 'Custom') },
    ],
    [t]
  )

  const principalItems = [
    { value: 'user', label: t('album_acl.principal_kinds.user', 'User') },
    { value: 'group', label: t('album_acl.principal_kinds.group', 'Group') },
  ]

  const sourceLabels: Record<string, string> = {
    system_admin: t('album_acl.sources.system_admin', 'System administrator'),
    legacy_owner: t('album_acl.sources.legacy_owner', 'Legacy owner'),
    direct: t('album_acl.sources.direct', 'Direct rule'),
    group: t('album_acl.sources.group', 'Group rule'),
    default_deny: t('album_acl.sources.default_deny', 'Default deny'),
    anonymous: t('album_acl.sources.anonymous', 'Anonymous'),
  }
  const sourceLabel = (source: string) => sourceLabels[source] ?? source

  if (loading) return null
  if (error || !data || !isAdmin) return null

  const entries = data.albumACL ?? []
  const effectiveDisplayError =
    effectiveError ??
    (effectiveQueryError
      ? `${t(
          'album_acl.effective_error',
          'Could not load effective permissions'
        )}: ${effectiveQueryError.message}`
      : null)

  const applyPreset = (value: AclPreset) => {
    setPreset(value)
    if (value !== 'custom') {
      setAllow([...ACL_PRESET_ALLOW[value]])
      setDeny([])
    }
  }

  const togglePermission = (
    permission: AlbumPermission,
    checked: boolean,
    target: 'allow' | 'deny'
  ) => {
    setPreset('custom')
    if (target === 'allow') {
      setAllow(previous =>
        checked
          ? [...new Set([...previous, permission])]
          : previous.filter(item => item !== permission)
      )
      if (checked) {
        setDeny(previous => previous.filter(item => item !== permission))
      }
    } else {
      setDeny(previous =>
        checked
          ? [...new Set([...previous, permission])]
          : previous.filter(item => item !== permission)
      )
      if (checked) {
        setAllow(previous => previous.filter(item => item !== permission))
      }
    }
  }

  const startEdit = (entry: AlbumACLEntry) => {
    if (entry.group) {
      setPrincipalKind('group')
      setSelectedGroupId(entry.group.id)
      setSelectedUserId('')
    } else {
      setPrincipalKind('user')
      setSelectedUserId(entry.user?.id ?? '')
      setSelectedGroupId('')
    }
    setAllow([...entry.allow])
    setDeny([...entry.deny])
    setPreset(presetForPermissions(entry.allow, entry.deny))
    setActionError(null)
  }

  const resetForm = () => {
    setPrincipalKind('user')
    setSelectedUserId('')
    setSelectedGroupId('')
    setAllow([...ACL_PRESET_ALLOW.viewer])
    setDeny([])
    setPreset('viewer')
  }

  const saveRule = async () => {
    setActionError(null)
    const principalId =
      principalKind === 'group' ? selectedGroupId.trim() : selectedUserId.trim()
    if (!principalId) {
      setActionError(
        principalKind === 'group'
          ? t('album_acl.group_required', 'Select or enter a group')
          : t('album_acl.user_required', 'Select or enter a user')
      )
      return
    }
    try {
      await setRule({
        variables: {
          albumId,
          ...(principalKind === 'group'
            ? { groupId: principalId }
            : { userId: principalId }),
          allow: ALBUM_PERMISSIONS.filter(permission =>
            allow.includes(permission)
          ),
          deny: ALBUM_PERMISSIONS.filter(permission =>
            deny.includes(permission)
          ),
        },
      })
      resetForm()
    } catch (mutationError) {
      setActionError(
        `${t(
          'album_acl.save_error',
          'Could not save ACL rule'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  const removeRule = async (entry: AlbumACLEntry) => {
    setActionError(null)
    const principalId = entry.group ? entry.group.id : entry.user?.id
    if (!principalId) return
    try {
      await deleteRule({
        variables: {
          albumId,
          ...(entry.group ? { groupId: principalId } : { userId: principalId }),
        },
      })
      if (
        (entry.group &&
          principalKind === 'group' &&
          selectedGroupId === principalId) ||
        (!entry.group &&
          principalKind === 'user' &&
          selectedUserId === principalId)
      ) {
        resetForm()
      }
    } catch (mutationError) {
      setActionError(
        `${t(
          'album_acl.delete_error',
          'Could not delete ACL rule'
        )}: ${errorMessage(mutationError)}`
      )
    }
  }

  const submitEffective = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setEffectiveError(null)
    const userId = effectiveUserId.trim()
    if (!userId) {
      setEffectiveError(t('album_acl.user_required', 'Select or enter a user'))
      return
    }
    loadEffective({ variables: { userId, albumId } })
  }

  const userItems = [
    { value: '', label: t('album_acl.select_user', 'Select user') },
    ...users.map(user => ({
      value: user.id,
      label: user.username,
    })),
  ]

  const groupItems = [
    { value: '', label: t('album_acl.select_group', 'Select group') },
    ...groups.map(group => ({
      value: group.id,
      label: group.name,
    })),
  ]

  return (
    <section data-testid="AlbumACLPanel" className="max-w-4xl">
      <div className="flex items-center gap-3 mb-4">
        <h2 className="text-2xl font-bold tracking-tight text-gray-900 dark:text-dark-text">
          {t('album_acl.title', 'Album access')}
        </h2>
        {isLegacyOwner && (
          <span className="rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-semibold uppercase ring-1 ring-inset ring-amber-200 text-amber-800 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30">
            {t('album_acl.legacy_owner_badge', 'Legacy owner')}
          </span>
        )}
      </div>

      <p className="text-sm text-gray-600 dark:text-gray-300 mb-6">
        {t(
          'album_acl.retention_note',
          'ACL rules do not keep an album available if its root path is missing.'
        )}
      </p>

      <MessageBox message={actionError} show={!!actionError} type="negative" />

      <div className="mb-8">
        <h3 className="mb-2 text-lg font-semibold text-gray-900 dark:text-dark-text">
          {t('album_acl.rules_title', 'Direct ACL rules')}
        </h3>

        {entries.length === 0 ? (
          <p className="text-sm italic text-gray-600 dark:text-gray-300">
            {t('album_acl.no_rules', 'No direct ACL rules')}
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="border-collapse w-full text-sm">
              <thead>
                <tr className="border-b border-gray-200 text-left text-xs font-semibold uppercase tracking-wider text-gray-500 dark:border-dark-border dark:text-gray-400">
                  <th className="px-3 py-2">
                    {t('album_acl.principal', 'Principal')}
                  </th>
                  <th className="px-3 py-2">{t('album_acl.allow', 'Allow')}</th>
                  <th className="px-3 py-2">{t('album_acl.deny', 'Deny')}</th>
                  <th className="px-3 py-2">
                    {t('album_acl.actions', 'Actions')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {entries.map(entry => {
                  const isGroup = !!entry.group
                  const principalName = entry.group
                    ? entry.group.name || entry.group.id
                    : entry.user
                    ? entry.user.username || entry.user.id
                    : '—'
                  return (
                    <tr
                      key={entry.id}
                      className="border-b border-gray-100 align-top dark:border-dark-border"
                    >
                      <td className="px-3 py-3">
                        <span>{principalName}</span>
                        {isGroup && (
                          <span className="ml-2 rounded-full bg-blue-50 px-2 py-0.5 text-[11px] font-semibold uppercase text-blue-700 dark:bg-blue-500/10 dark:text-blue-300">
                            {t('album_acl.group_badge', 'Group')}
                          </span>
                        )}
                      </td>
                      <td className="px-3 py-3">
                        {entry.allow.map(permission => (
                          <span
                            key={permission}
                            className="mb-1 mr-1 inline-block rounded-full bg-emerald-50 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300"
                          >
                            {permissionLabels[permission]}
                          </span>
                        ))}
                      </td>
                      <td className="px-3 py-3">
                        {entry.deny.map(permission => (
                          <span
                            key={permission}
                            className="mb-1 mr-1 inline-block rounded-full bg-red-50 px-2 py-0.5 text-xs font-medium text-red-700 dark:bg-red-500/10 dark:text-red-300"
                          >
                            {permissionLabels[permission]}
                          </span>
                        ))}
                      </td>
                      <td className="px-3 py-3">
                        <ButtonGroup>
                          <Button
                            type="button"
                            aria-label={`${t(
                              'album_acl.edit',
                              'Edit'
                            )} ACL for ${principalName}`}
                            onClick={() => startEdit(entry)}
                          >
                            {t('album_acl.edit', 'Edit')}
                          </Button>
                          <Button
                            type="button"
                            variant="negative"
                            disabled={deleting}
                            aria-label={`${t(
                              'album_acl.delete',
                              'Delete'
                            )} ACL for ${principalName}`}
                            onClick={() => removeRule(entry)}
                          >
                            {t('album_acl.delete', 'Delete')}
                          </Button>
                        </ButtonGroup>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="mb-8">
        <h3 className="mb-3 text-lg font-semibold text-gray-900 dark:text-dark-text">
          {t('album_acl.rule_editor_title', 'Add or edit rule')}
        </h3>

        <div className="mb-4 max-w-sm">
          <label className="block text-sm">
            <span className="block text-xs uppercase font-semibold mb-1">
              {t('album_acl.principal_type', 'Principal type')}
            </span>
            <Dropdown
              aria-label={t('album_acl.principal_type', 'Principal type')}
              items={principalItems}
              selected={principalKind}
              setSelected={value => setPrincipalKind(value as PrincipalKind)}
              className="w-full"
            />
          </label>
        </div>

        <div className="mb-4 max-w-sm">
          {principalKind === 'user' ? (
            isAdmin && users.length > 0 ? (
              <label className="block text-sm">
                <span className="block text-xs uppercase font-semibold mb-1">
                  {t('album_acl.user', 'User')}
                </span>
                <Dropdown
                  aria-label={t('album_acl.user', 'User')}
                  items={userItems}
                  selected={selectedUserId}
                  setSelected={setSelectedUserId}
                  className="w-full"
                />
              </label>
            ) : (
              <TextField
                label={t('album_acl.user_id', 'User ID')}
                value={selectedUserId}
                onChange={event => setSelectedUserId(event.target.value)}
                fullWidth
              />
            )
          ) : isAdmin && groups.length > 0 ? (
            <label className="block text-sm">
              <span className="block text-xs uppercase font-semibold mb-1">
                {t('album_acl.group', 'Group')}
              </span>
              <Dropdown
                aria-label={t('album_acl.group', 'Group')}
                items={groupItems}
                selected={selectedGroupId}
                setSelected={setSelectedGroupId}
                className="w-full"
              />
            </label>
          ) : (
            <TextField
              label={t('album_acl.group_id', 'Group ID')}
              value={selectedGroupId}
              onChange={event => setSelectedGroupId(event.target.value)}
              fullWidth
            />
          )}
        </div>

        <div className="mb-4 max-w-sm">
          <label className="block text-sm">
            <span className="block text-xs uppercase font-semibold mb-1">
              {t('album_acl.preset', 'Permission preset')}
            </span>
            <Dropdown
              aria-label={t('album_acl.preset', 'Permission preset')}
              items={presetItems}
              selected={preset}
              setSelected={value => applyPreset(value as AclPreset)}
              className="w-full"
            />
          </label>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 mb-4 max-w-xl">
          {ALBUM_PERMISSIONS.map(permission => (
            <div key={permission} className="flex gap-4">
              <Checkbox
                label={`${t('album_acl.allow', 'Allow')} ${
                  permissionLabels[permission]
                }`}
                checked={allow.includes(permission)}
                onChange={event =>
                  togglePermission(permission, event.target.checked, 'allow')
                }
              />
              <Checkbox
                label={`${t('album_acl.deny', 'Deny')} ${
                  permissionLabels[permission]
                }`}
                checked={deny.includes(permission)}
                onChange={event =>
                  togglePermission(permission, event.target.checked, 'deny')
                }
              />
            </div>
          ))}
        </div>

        <Button
          type="button"
          variant="positive"
          disabled={saving}
          onClick={() => {
            void saveRule()
          }}
        >
          {t('album_acl.save', 'Save rule')}
        </Button>
      </div>

      {isAdmin && (
        <div>
          <h3 className="mb-3 text-lg font-semibold text-gray-900 dark:text-dark-text">
            {t('album_acl.effective_title', 'Effective permissions')}
          </h3>
          <form onSubmit={submitEffective} className="mb-4">
            <div className="flex flex-wrap gap-3 items-end">
              <div className="w-40">
                <TextField
                  label={t('album_acl.user_id', 'User ID')}
                  value={effectiveUserId}
                  onChange={event => setEffectiveUserId(event.target.value)}
                  fullWidth
                />
              </div>
              <div className="w-40">
                <TextField
                  label={t('album_acl.album_id', 'Album ID')}
                  value={albumId}
                  disabled
                  fullWidth
                />
              </div>
              <Button type="submit" disabled={effectiveLoading}>
                {t('album_acl.effective_submit', 'View effective permissions')}
              </Button>
            </div>
          </form>

          <MessageBox
            message={effectiveDisplayError}
            show={!!effectiveDisplayError}
            type="negative"
          />

          {effectiveData && (
            <div className="overflow-x-auto">
              <table className="border-collapse w-full text-sm">
                <thead>
                  <tr className="border-b border-gray-200 text-left text-xs font-semibold uppercase tracking-wider text-gray-500 dark:border-dark-border dark:text-gray-400">
                    <th className="px-3 py-2">
                      {t('album_acl.permission', 'Permission')}
                    </th>
                    <th className="px-3 py-2">
                      {t('album_acl.allowed', 'Allowed')}
                    </th>
                    <th className="px-3 py-2">
                      {t('album_acl.source', 'Source')}
                    </th>
                    <th className="px-3 py-2">
                      {t('album_acl.explanation', 'Explanation')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {effectiveData.effectiveAlbumPermissions.map(entry => {
                    const explanationParts: string[] = []
                    if (entry.groupName) {
                      explanationParts.push(entry.groupName)
                    }
                    if (entry.ruleAlbumId) {
                      explanationParts.push(
                        entry.inherited
                          ? `${t(
                              'album_acl.inherited_from',
                              'Inherited from album'
                            )} #${entry.ruleAlbumId}`
                          : t('album_acl.applied_here', 'Applied on this album')
                      )
                    }
                    const explanation =
                      explanationParts.length > 0
                        ? explanationParts.join(' · ')
                        : '—'
                    return (
                      <tr
                        key={entry.permission}
                        className="border-b border-gray-100 dark:border-dark-border"
                      >
                        <td className="px-3 py-2.5">
                          {permissionLabels[entry.permission]}
                        </td>
                        <td className="px-3 py-2.5">
                          {entry.allowed
                            ? t('album_acl.effective_allowed', 'Allowed')
                            : t('album_acl.effective_denied', 'Denied')}
                        </td>
                        <td className="px-3 py-2.5">
                          {sourceLabel(entry.source)}
                        </td>
                        <td className="px-3 py-2.5">{explanation}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </section>
  )
}

export default AlbumACLPanel
