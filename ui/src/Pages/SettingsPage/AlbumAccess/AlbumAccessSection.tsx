import React, { useMemo, useState } from 'react'
import { useMutation, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import Checkbox from '../../../primitives/form/Checkbox'
import Dropdown from '../../../primitives/form/Dropdown'
import MessageBox from '../../../primitives/form/MessageBox'
import SettingsPanel from '../SettingsPanel'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'
import {
  ACL_PRESET_ALLOW,
  ALBUM_ACL_GROUPS_QUERY,
  ALBUM_PERMISSIONS,
  AlbumACLEntry,
  AlbumACLGroupsQueryData,
  AclPreset,
  DELETE_ALBUM_ACL_MUTATION,
  DeleteAlbumACLMutationData,
  DeleteAlbumACLMutationVariables,
  SET_ALBUM_ACL_MUTATION,
  SetAlbumACLMutationData,
  SetAlbumACLMutationVariables,
  presetForPermissions,
} from '../../../components/albumACL/aclQueries'
import {
  ALBUM_ACCESS_ALBUMS_QUERY,
  ALBUM_ACCESS_USERS_QUERY,
  AlbumAccessAlbum,
  AlbumAccessAlbumsQueryData,
  AlbumAccessGrant,
  AlbumAccessUsersQueryData,
  PRINCIPAL_ALBUM_ACL_QUERY,
  PrincipalAlbumACLQueryData,
  PrincipalAlbumACLQueryVariables,
  USER_ALBUM_ACCESS_QUERY,
  UserAlbumAccessQueryData,
  UserAlbumAccessQueryVariables,
} from './albumAccessQueries'

type PrincipalKind = 'user' | 'group'
type PresetName = Exclude<AclPreset, 'custom'>

type AlbumAccessNode = {
  album: AlbumAccessAlbum
  children: AlbumAccessNode[]
}

const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : String(error)

const compareAlbums = (a: AlbumAccessAlbum, b: AlbumAccessAlbum) => {
  const byTitle = a.title.localeCompare(b.title, undefined, {
    sensitivity: 'base',
  })
  return byTitle !== 0 ? byTitle : a.id.localeCompare(b.id)
}

const buildAlbumTree = (albums: AlbumAccessAlbum[]): AlbumAccessNode[] => {
  const byId = new Map(albums.map(album => [album.id, album]))
  const childrenByParent = new Map<string | null, AlbumAccessAlbum[]>()

  for (const album of albums) {
    const parentId =
      album.parentAlbumId && byId.has(album.parentAlbumId)
        ? album.parentAlbumId
        : null
    const siblings = childrenByParent.get(parentId) ?? []
    siblings.push(album)
    childrenByParent.set(parentId, siblings)
  }

  for (const siblings of childrenByParent.values()) {
    siblings.sort(compareAlbums)
  }

  const visited = new Set<string>()
  const buildNode = (album: AlbumAccessAlbum): AlbumAccessNode => {
    visited.add(album.id)
    const children = (childrenByParent.get(album.id) ?? [])
      .filter(child => !visited.has(child.id))
      .map(child => buildNode(child))
    return { album, children }
  }

  const roots = (childrenByParent.get(null) ?? [])
    .filter(album => !visited.has(album.id))
    .map(album => buildNode(album))
  const remaining = albums
    .filter(album => !visited.has(album.id))
    .sort(compareAlbums)
  for (const album of remaining) {
    if (!visited.has(album.id)) {
      roots.push(buildNode(album))
    }
  }

  return roots
}

const collectSubtree = (node: AlbumAccessNode): AlbumAccessAlbum[] => [
  node.album,
  ...node.children.flatMap(child => collectSubtree(child)),
]

const inheritedFromTitle = (
  album: AlbumAccessAlbum,
  albumById: Map<string, AlbumAccessAlbum>,
  ruleByAlbum: Map<string, AlbumACLEntry>
): string | null => {
  if (ruleByAlbum.has(album.id)) return null

  const visited = new Set<string>([album.id])
  let parentId = album.parentAlbumId
  while (parentId) {
    if (visited.has(parentId)) return null
    visited.add(parentId)
    const parent = albumById.get(parentId)
    if (!parent) return null
    if (ruleByAlbum.has(parent.id)) return parent.title
    parentId = parent.parentAlbumId
  }
  return null
}

const AlbumAccessSection = () => {
  const { t } = useTranslation()

  const [principalKind, setPrincipalKind] = useState<PrincipalKind>('user')
  const [selectedUserId, setSelectedUserId] = useState('')
  const [selectedGroupId, setSelectedGroupId] = useState('')
  const [defaultPreset, setDefaultPreset] = useState<PresetName>('viewer')
  const [expandedAlbumIds, setExpandedAlbumIds] = useState<Set<string>>(
    () => new Set()
  )
  const [pendingAlbumIds, setPendingAlbumIds] = useState<Set<string>>(
    () => new Set()
  )
  const [actionError, setActionError] = useState<string | null>(null)

  const { data: usersData, error: usersError } =
    useQuery<AlbumAccessUsersQueryData>(ALBUM_ACCESS_USERS_QUERY)
  const { data: groupsData, error: groupsError } =
    useQuery<AlbumACLGroupsQueryData>(ALBUM_ACL_GROUPS_QUERY)
  const {
    data: albumsData,
    loading: albumsLoading,
    error: albumsError,
  } = useQuery<AlbumAccessAlbumsQueryData>(ALBUM_ACCESS_ALBUMS_QUERY, {
    fetchPolicy: 'network-only',
  })

  const principalId =
    principalKind === 'user' ? selectedUserId : selectedGroupId

  const {
    data: rulesData,
    loading: rulesLoading,
    error: rulesError,
    refetch: refetchRules,
  } = useQuery<PrincipalAlbumACLQueryData, PrincipalAlbumACLQueryVariables>(
    PRINCIPAL_ALBUM_ACL_QUERY,
    {
      variables: principalId
        ? principalKind === 'user'
          ? { userId: principalId }
          : { groupId: principalId }
        : {},
      skip: !principalId,
      fetchPolicy: 'network-only',
    }
  )

  const {
    data: accessData,
    loading: accessLoading,
    error: accessError,
    refetch: refetchAccess,
  } = useQuery<UserAlbumAccessQueryData, UserAlbumAccessQueryVariables>(
    USER_ALBUM_ACCESS_QUERY,
    {
      variables: { userId: selectedUserId },
      skip: principalKind !== 'user' || !selectedUserId,
      fetchPolicy: 'network-only',
    }
  )

  const [setRule] = useMutation<
    SetAlbumACLMutationData,
    SetAlbumACLMutationVariables
  >(SET_ALBUM_ACL_MUTATION)
  const [deleteRule] = useMutation<
    DeleteAlbumACLMutationData,
    DeleteAlbumACLMutationVariables
  >(DELETE_ALBUM_ACL_MUTATION)

  const users = usersData?.user ?? []
  const groups = groupsData?.groups ?? []
  const albums = albumsData?.myAlbums ?? []

  const albumTree = useMemo(() => buildAlbumTree(albums), [albumsData])
  const expandableAlbumIds = useMemo(() => {
    const ids: string[] = []
    const walk = (node: AlbumAccessNode) => {
      if (node.children.length > 0) {
        ids.push(node.album.id)
        node.children.forEach(walk)
      }
    }
    albumTree.forEach(walk)
    return ids
  }, [albumTree])
  const subtreeByAlbum = useMemo(() => {
    const map = new Map<string, AlbumAccessAlbum[]>()
    const index = (node: AlbumAccessNode): AlbumAccessAlbum[] => {
      const subtree = collectSubtree(node)
      map.set(node.album.id, subtree)
      for (const child of node.children) {
        index(child)
      }
      return subtree
    }
    for (const root of albumTree) {
      index(root)
    }
    return map
  }, [albumTree])
  const albumById = useMemo(
    () => new Map(albums.map(album => [album.id, album])),
    [albumsData]
  )
  const ruleByAlbum = useMemo(() => {
    const map = new Map<string, AlbumACLEntry>()
    if (!principalId) return map
    for (const rule of rulesData?.principalAlbumACL ?? []) {
      map.set(rule.albumId, rule)
    }
    return map
  }, [principalId, rulesData])

  const isUserPrincipal = principalKind === 'user'
  const effectiveByAlbum = useMemo(() => {
    const map = new Map<string, AlbumAccessGrant>()
    if (!isUserPrincipal || !selectedUserId || accessLoading || !accessData) {
      return map
    }
    for (const grant of accessData.userAlbumAccess ?? []) {
      map.set(grant.albumId, grant)
    }
    return map
  }, [accessData, accessLoading, isUserPrincipal, selectedUserId])

  const presetItems = useMemo(
    () => [
      { value: 'viewer', label: t('album_acl.presets.viewer', 'Viewer') },
      {
        value: 'viewer_download',
        label: t('album_acl.presets.viewer_download', 'Viewer + Download'),
      },
      { value: 'editor', label: t('album_acl.presets.editor', 'Editor') },
      { value: 'manager', label: t('album_acl.presets.manager', 'Manager') },
    ],
    [t]
  )

  const customPresetItem = {
    value: 'custom',
    label: t('album_acl.presets.custom', 'Custom'),
  }

  const principalKindItems = [
    { value: 'user', label: t('album_acl.principal_kinds.user', 'User') },
    { value: 'group', label: t('album_acl.principal_kinds.group', 'Group') },
  ]

  const userItems = [
    { value: '', label: t('album_acl.select_user', 'Select user') },
    ...users.map(user => ({ value: user.id, label: user.username })),
  ]

  const groupItems = [
    { value: '', label: t('album_acl.select_group', 'Select group') },
    ...groups.map(group => ({ value: group.id, label: group.name })),
  ]

  const selectedUser =
    principalKind === 'user'
      ? users.find(user => user.id === selectedUserId)
      : undefined

  const handlePrincipalKindChange = (value: string) => {
    setPrincipalKind(value as PrincipalKind)
    setSelectedUserId('')
    setSelectedGroupId('')
    setActionError(null)
  }

  const currentPrincipalId =
    principalKind === 'user' ? selectedUserId : selectedGroupId

  const principalVariables = (targetId: string) =>
    principalKind === 'user' ? { userId: targetId } : { groupId: targetId }

  const setAlbumsPending = (albumIds: string[], pending: boolean) => {
    setPendingAlbumIds(current => {
      const next = new Set(current)
      for (const albumId of albumIds) {
        if (pending) next.add(albumId)
        else next.delete(albumId)
      }
      return next
    })
  }

  const allExpanded =
    expandableAlbumIds.length > 0 &&
    expandableAlbumIds.every(albumId => expandedAlbumIds.has(albumId))

  const toggleAllExpanded = () => {
    setExpandedAlbumIds(allExpanded ? new Set() : new Set(expandableAlbumIds))
  }

  const toggleAlbumExpanded = (albumId: string) => {
    setExpandedAlbumIds(current => {
      const next = new Set(current)
      if (next.has(albumId)) next.delete(albumId)
      else next.add(albumId)
      return next
    })
  }

  const savePreset = async (album: AlbumAccessAlbum, preset: PresetName) => {
    const targetId = currentPrincipalId
    if (!targetId) return
    const subtree = subtreeByAlbum.get(album.id) ?? [album]
    const targetIds = subtree.map(item => item.id)
    if (targetIds.some(albumId => pendingAlbumIds.has(albumId))) return

    setActionError(null)
    setAlbumsPending(targetIds, true)
    const allow = ALBUM_PERMISSIONS.filter(permission =>
      ACL_PRESET_ALLOW[preset].includes(permission)
    )

    try {
      for (const targetAlbum of subtree) {
        const existingRule = ruleByAlbum.get(targetAlbum.id)
        if (
          existingRule &&
          presetForPermissions(existingRule.allow, existingRule.deny) === preset
        ) {
          continue
        }
        await setRule({
          variables: {
            albumId: targetAlbum.id,
            ...principalVariables(targetId),
            allow,
            deny: [],
          },
        })
      }
      await Promise.all([
        refetchRules(),
        isUserPrincipal ? refetchAccess() : Promise.resolve(),
      ])
    } catch (mutationError) {
      setActionError(
        `${t(
          'album_access.settings.save_error',
          'Could not save access rule'
        )}: ${errorMessage(mutationError)}`
      )
    } finally {
      setAlbumsPending(targetIds, false)
    }
  }

  const removeRule = async (album: AlbumAccessAlbum) => {
    const targetId = currentPrincipalId
    if (!targetId) return
    const subtree = subtreeByAlbum.get(album.id) ?? [album]
    const targetIds = subtree.map(item => item.id)
    if (targetIds.some(albumId => pendingAlbumIds.has(albumId))) return
    const albumsToDelete = subtree.filter(target => ruleByAlbum.has(target.id))

    setActionError(null)
    setAlbumsPending(targetIds, true)
    try {
      for (const targetAlbum of albumsToDelete) {
        await deleteRule({
          variables: {
            albumId: targetAlbum.id,
            ...principalVariables(targetId),
          },
        })
      }
      await Promise.all([
        refetchRules(),
        isUserPrincipal ? refetchAccess() : Promise.resolve(),
      ])
    } catch (mutationError) {
      setActionError(
        `${t(
          'album_access.settings.delete_error',
          'Could not delete access rule'
        )}: ${errorMessage(mutationError)}`
      )
    } finally {
      setAlbumsPending(targetIds, false)
    }
  }

  const albumsInLibrary = useMemo(
    () => new Set(albums.map(album => album.id)),
    [albumsData]
  )
  const grantedAlbumCount = useMemo(() => {
    const grantedIds = new Set<string>()
    for (const albumId of ruleByAlbum.keys()) {
      if (albumsInLibrary.has(albumId)) grantedIds.add(albumId)
    }
    if (isUserPrincipal) {
      for (const albumId of effectiveByAlbum.keys()) {
        if (albumsInLibrary.has(albumId)) grantedIds.add(albumId)
      }
    }
    return grantedIds.size
  }, [albumsInLibrary, effectiveByAlbum, isUserPrincipal, ruleByAlbum])

  const loadError =
    albumsError ??
    rulesError ??
    (isUserPrincipal ? accessError : undefined) ??
    usersError ??
    groupsError
  const loadErrorMessage = loadError
    ? `${t(
        'album_access.settings.load_error',
        'Could not load album access'
      )}: ${errorMessage(loadError)}`
    : null

  const effectiveAccessBadge = (
    album: AlbumAccessAlbum,
    grant: AlbumAccessGrant
  ): string | null => {
    if (grant.source === 'system_admin') return null
    if (grant.source === 'direct') {
      if (!grant.inherited || !grant.ruleAlbumId) return null
      const title = albumById.get(grant.ruleAlbumId)?.title ?? grant.ruleAlbumId
      return t(
        'album_access.settings.inherited_from',
        'Inherited from "{{name}}"',
        { name: title }
      )
    }
    if (grant.source === 'group') {
      const groupName = grant.groupName ?? t('album_acl.group', 'Group')
      if (grant.inherited && grant.ruleAlbumId) {
        const title = albumById.get(grant.ruleAlbumId)?.title
        if (title) {
          return t(
            'album_access.settings.inherited_from_group',
            'Inherited from "{{album}}" via group "{{group}}"',
            { album: title, group: groupName }
          )
        }
      }
      return t(
        'album_access.settings.access_via_group',
        'Access via group "{{group}}"',
        { group: groupName }
      )
    }
    if (grant.source === 'legacy_owner') {
      if (grant.inherited && grant.ruleAlbumId) {
        const title = albumById.get(grant.ruleAlbumId)?.title
        if (title) {
          return t(
            'album_access.settings.inherited_from_root',
            'Inherited from root folder "{{name}}"',
            { name: title }
          )
        }
      }
      return t('album_access.settings.access_root_folder', 'Root folder access')
    }
    return null
  }

  const renderAlbumNode = (node: AlbumAccessNode, depth: number) => {
    const { album } = node
    const rule = ruleByAlbum.get(album.id)
    const effectiveGrant = isUserPrincipal
      ? effectiveByAlbum.get(album.id)
      : undefined
    const checked = !!rule || !!effectiveGrant
    const effectiveOnly = checked && !rule
    const rowPreset = rule
      ? presetForPermissions(rule.allow, rule.deny)
      : defaultPreset
    const inherited = !isUserPrincipal
      ? inheritedFromTitle(album, albumById, ruleByAlbum)
      : null
    const badge = !rule
      ? effectiveGrant
        ? effectiveAccessBadge(album, effectiveGrant)
        : inherited
        ? t(
            'album_access.settings.inherited_from',
            'Inherited from "{{name}}"',
            { name: inherited }
          )
        : null
      : null
    const rowPending = pendingAlbumIds.has(album.id)
    const rowDisabled =
      rowPending ||
      rulesLoading ||
      !principalId ||
      !rulesData ||
      (isUserPrincipal && (accessLoading || !accessData))
    const hasChildren = node.children.length > 0
    const expanded = expandedAlbumIds.has(album.id)

    return (
      <React.Fragment key={album.id}>
        <div
          className="flex flex-wrap items-center gap-2.5 border-b border-gray-100 py-2 pr-1 last:border-b-0 dark:border-dark-border"
          style={{ paddingLeft: depth * 20 }}
        >
          {hasChildren ? (
            <button
              type="button"
              aria-label={
                expanded
                  ? t(
                      'album_access.settings.collapse_album',
                      'Collapse {{name}}',
                      { name: album.title }
                    )
                  : t('album_access.settings.expand_album', 'Expand {{name}}', {
                      name: album.title,
                    })
              }
              aria-expanded={expanded}
              onClick={() => toggleAlbumExpanded(album.id)}
              className="flex h-6 w-6 items-center justify-center rounded-md text-gray-500 outline-none transition-colors hover:bg-gray-100 hover:text-gray-800 focus-visible:ring-2 focus-visible:ring-blue-400 dark:hover:bg-dark-bg dark:hover:text-gray-200"
            >
              <span aria-hidden="true">{expanded ? '▾' : '▸'}</span>
            </button>
          ) : (
            <span aria-hidden="true" className="h-6 w-6" />
          )}

          <Checkbox
            label={album.title}
            checked={checked}
            disabled={rowDisabled || effectiveOnly}
            onChange={event => {
              if (event.target.checked) {
                void savePreset(album, defaultPreset)
              } else {
                void removeRule(album)
              }
            }}
          />

          {checked && rule && (
            <Dropdown
              aria-label={t(
                'album_access.settings.preset_for_album',
                'Preset for {{name}}',
                { name: album.title }
              )}
              items={
                rowPreset === 'custom'
                  ? [...presetItems, customPresetItem]
                  : presetItems
              }
              selected={rowPreset}
              disabled={rowDisabled}
              setSelected={value => {
                if (value === 'custom') return
                void savePreset(album, value as PresetName)
              }}
              className="text-sm"
            />
          )}

          {badge && (
            <span className="rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-800 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30">
              {badge}
            </span>
          )}
        </div>

        {hasChildren &&
          expanded &&
          node.children.map(child => renderAlbumNode(child, depth + 1))}
      </React.Fragment>
    )
  }

  return (
    <SettingsPanel
      id="album-access"
      testId="AlbumAccessSection"
      tone="violet"
      icon={<SettingsSectionIcon name="album-access" className="h-5 w-5" />}
      title={t('album_access.settings.title', 'Album access')}
      description={t(
        'album_access.settings.description',
        'Choose a user or group and tick the albums they can access.'
      )}
    >
      <MessageBox message={actionError} show={!!actionError} type="negative" />
      <MessageBox
        message={loadErrorMessage}
        show={!!loadErrorMessage}
        type="negative"
      />

      <div className="mb-4 flex flex-wrap items-end gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 dark:border-dark-border dark:bg-dark-bg">
        <label className="block text-sm">
          <span className="block text-xs uppercase font-semibold mb-1">
            {t('album_access.settings.principal_type', 'Principal type')}
          </span>
          <Dropdown
            aria-label={t(
              'album_access.settings.principal_type',
              'Principal type'
            )}
            items={principalKindItems}
            selected={principalKind}
            setSelected={handlePrincipalKindChange}
            className="w-40"
          />
        </label>

        {principalKind === 'user' ? (
          <label className="block text-sm">
            <span className="block text-xs uppercase font-semibold mb-1">
              {t('album_acl.user', 'User')}
            </span>
            <Dropdown
              aria-label={t('album_acl.user', 'User')}
              items={userItems}
              selected={selectedUserId}
              setSelected={value => {
                setSelectedUserId(value)
                setSelectedGroupId('')
                setActionError(null)
              }}
              className="w-56"
            />
          </label>
        ) : (
          <label className="block text-sm">
            <span className="block text-xs uppercase font-semibold mb-1">
              {t('album_acl.group', 'Group')}
            </span>
            <Dropdown
              aria-label={t('album_acl.group', 'Group')}
              items={groupItems}
              selected={selectedGroupId}
              setSelected={value => {
                setSelectedGroupId(value)
                setSelectedUserId('')
                setActionError(null)
              }}
              className="w-56"
            />
          </label>
        )}

        <label className="block text-sm">
          <span className="block text-xs uppercase font-semibold mb-1">
            {t(
              'album_access.settings.default_preset',
              'Preset for new checkboxes'
            )}
          </span>
          <Dropdown
            aria-label={t(
              'album_access.settings.default_preset',
              'Preset for new checkboxes'
            )}
            items={presetItems}
            selected={defaultPreset}
            setSelected={value => setDefaultPreset(value as PresetName)}
            className="w-48"
          />
        </label>
      </div>

      {principalKind === 'user' && selectedUser?.admin && (
        <MessageBox
          message={t(
            'album_access.settings.admin_notice',
            'System administrators have access to all albums.'
          )}
          show
          type="neutral"
        />
      )}

      {!albumsLoading && !albumsError && albumTree.length === 0 && (
        <p className="text-sm italic text-gray-600 dark:text-gray-300">
          {t('album_access.settings.no_albums', 'No albums')}
        </p>
      )}

      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium text-gray-500 dark:text-gray-400">
          {selectedUser || selectedGroupId || principalId
            ? t(
                'album_access.settings.granted_summary',
                '{{granted}} of {{total}} albums',
                { granted: grantedAlbumCount, total: albums.length }
              )
            : t('album_access.settings.albums_total', '{{total}} albums', {
                total: albums.length,
              })}
        </span>
        {expandableAlbumIds.length > 0 && (
          <button
            type="button"
            onClick={toggleAllExpanded}
            className="rounded-md px-2 py-1 text-xs font-semibold text-blue-600 outline-none hover:bg-blue-50 focus-visible:ring-2 focus-visible:ring-blue-400 dark:text-blue-400 dark:hover:bg-blue-500/10"
          >
            {allExpanded
              ? t('album_access.settings.collapse_all', 'Collapse all')
              : t('album_access.settings.expand_all', 'Expand all')}
          </button>
        )}
      </div>

      <div className="overflow-hidden rounded-xl border border-gray-200 px-2 dark:border-dark-border">
        {albumTree.map(node => renderAlbumNode(node, 0))}
      </div>
    </SettingsPanel>
  )
}

export default AlbumAccessSection
