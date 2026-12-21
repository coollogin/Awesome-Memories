import { gql, useQuery } from '@apollo/client'

export type AlbumPermission =
  | 'read'
  | 'download'
  | 'write'
  | 'share'
  | 'manage'

export const ALBUM_PERMISSIONS: AlbumPermission[] = [
  'read',
  'download',
  'write',
  'share',
  'manage',
]

export type AclPreset =
  | 'viewer'
  | 'viewer_download'
  | 'editor'
  | 'manager'
  | 'custom'

export const ACL_PRESET_ALLOW: Record<
  Exclude<AclPreset, 'custom'>,
  AlbumPermission[]
> = {
  viewer: ['read'],
  viewer_download: ['read', 'download'],
  editor: ['read', 'write'],
  manager: ['read', 'download', 'write', 'share', 'manage'],
}

export function samePermissions(
  a: AlbumPermission[],
  b: AlbumPermission[]
): boolean {
  return a.length === b.length && a.every(permission => b.includes(permission))
}

export function presetForPermissions(
  allow: AlbumPermission[],
  deny: AlbumPermission[]
): AclPreset {
  if (deny.length > 0) return 'custom'
  const presets = Object.keys(ACL_PRESET_ALLOW) as Exclude<
    AclPreset,
    'custom'
  >[]
  return (
    presets.find(preset =>
      samePermissions(ACL_PRESET_ALLOW[preset], allow)
    ) ?? 'custom'
  )
}

export interface AlbumACLUser {
  id: string
  username: string
}

export interface AlbumACLGroup {
  id: string
  name: string
  description?: string | null
}

export interface AlbumACLEntry {
  id: string
  albumId: string
  user?: AlbumACLUser | null
  group?: AlbumACLGroup | null
  allow: AlbumPermission[]
  deny: AlbumPermission[]
}

export interface EffectiveAlbumPermission {
  permission: AlbumPermission
  allowed: boolean
  source: string
  ruleId?: string | null
  groupId?: string | null
  groupName?: string | null
  ruleAlbumId?: string | null
  inherited: boolean
}

export interface MyAlbumPermissionsQueryData {
  myAlbumPermissions: EffectiveAlbumPermission[]
}

export interface MyAlbumPermissionsQueryVariables {
  albumId: string
}

const EFFECTIVE_PERMISSION_FIELDS = `
  permission
  allowed
  source
  ruleId
  groupId
  groupName
  ruleAlbumId
  inherited
`

export const MY_ALBUM_PERMISSIONS_QUERY = gql`
  query myAlbumPermissionsQuery($albumId: ID!) {
    myAlbumPermissions(albumId: $albumId) {
      ${EFFECTIVE_PERMISSION_FIELDS}
    }
  }
`

export const ALBUM_ACL_QUERY = gql`
  query albumACLQuery($albumId: ID!) {
    albumACL(albumId: $albumId) {
      id
      albumId
      user {
        id
        username
      }
      group {
        id
        name
      }
      allow
      deny
    }
    myAlbumPermissions(albumId: $albumId) {
      ${EFFECTIVE_PERMISSION_FIELDS}
    }
    myUser {
      id
      admin
    }
  }
`

export interface AlbumACLQueryData {
  albumACL: AlbumACLEntry[]
  myAlbumPermissions: EffectiveAlbumPermission[]
  myUser: {
    id: string
    admin: boolean
  }
}

export interface AlbumACLQueryVariables {
  albumId: string
}

export const ALBUM_ACL_USERS_QUERY = gql`
  query albumACLUsers {
    user {
      id
      username
    }
  }
`

export interface AlbumACLUsersQueryData {
  user: AlbumACLUser[]
}

export const ALBUM_ACL_GROUPS_QUERY = gql`
  query albumACLGroups {
    groups {
      id
      name
    }
  }
`

export interface AlbumACLGroupsQueryData {
  groups: AlbumACLGroup[]
}

export const EFFECTIVE_ALBUM_PERMISSIONS_QUERY = gql`
  query effectiveAlbumPermissionsQuery($userId: ID!, $albumId: ID!) {
    effectiveAlbumPermissions(userId: $userId, albumId: $albumId) {
      ${EFFECTIVE_PERMISSION_FIELDS}
    }
  }
`

export interface EffectiveAlbumPermissionsQueryData {
  effectiveAlbumPermissions: EffectiveAlbumPermission[]
}

export interface EffectiveAlbumPermissionsQueryVariables {
  userId: string
  albumId: string
}

export const SET_ALBUM_ACL_MUTATION = gql`
  mutation setAlbumACL(
    $albumId: ID!
    $userId: ID
    $groupId: ID
    $allow: [AlbumPermission!]!
    $deny: [AlbumPermission!]!
  ) {
    setAlbumACL(
      albumId: $albumId
      userId: $userId
      groupId: $groupId
      allow: $allow
      deny: $deny
    ) {
      id
      albumId
      user {
        id
        username
      }
      group {
        id
        name
      }
      allow
      deny
    }
  }
`

export interface SetAlbumACLMutationData {
  setAlbumACL: AlbumACLEntry | null
}

export interface SetAlbumACLMutationVariables {
  albumId: string
  userId?: string | null
  groupId?: string | null
  allow: AlbumPermission[]
  deny: AlbumPermission[]
}

export const DELETE_ALBUM_ACL_MUTATION = gql`
  mutation deleteAlbumACL($albumId: ID!, $userId: ID, $groupId: ID) {
    deleteAlbumACL(albumId: $albumId, userId: $userId, groupId: $groupId)
  }
`

export interface DeleteAlbumACLMutationData {
  deleteAlbumACL: boolean
}

export interface DeleteAlbumACLMutationVariables {
  albumId: string
  userId?: string | null
  groupId?: string | null
}

export function hasPermission(
  permissions: EffectiveAlbumPermission[] | undefined,
  permission: AlbumPermission
): boolean {
  return (
    permissions?.some(
      entry => entry.permission === permission && entry.allowed
    ) ?? false
  )
}

export function useAlbumPermissions(albumId?: string | null) {
  const { data, loading, error } = useQuery<
    MyAlbumPermissionsQueryData,
    MyAlbumPermissionsQueryVariables
  >(MY_ALBUM_PERMISSIONS_QUERY, {
    variables: { albumId: albumId ?? '' },
    skip: !albumId,
  })

  const permissions = data?.myAlbumPermissions ?? []

  return {
    permissions,
    loading,
    error,
    can: (permission: AlbumPermission) =>
      hasPermission(permissions, permission),
  }
}
