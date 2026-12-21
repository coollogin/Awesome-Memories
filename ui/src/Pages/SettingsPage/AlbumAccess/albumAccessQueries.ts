import { gql } from '@apollo/client'
import { AlbumACLEntry } from '../../../components/albumACL/aclQueries'

export interface AlbumAccessUser {
  id: string
  username: string
  admin: boolean
}

export interface AlbumAccessUsersQueryData {
  user: AlbumAccessUser[]
}

export const ALBUM_ACCESS_USERS_QUERY = gql`
  query settingsAlbumAccessUsers {
    user {
      id
      username
      admin
    }
  }
`

export interface AlbumAccessAlbum {
  id: string
  title: string
  filePath: string
  parentAlbumId: string | null
}

export interface AlbumAccessAlbumsQueryData {
  myAlbums: AlbumAccessAlbum[]
}

export const ALBUM_ACCESS_ALBUMS_QUERY = gql`
  query settingsAlbumAccessAlbums {
    myAlbums(showEmpty: true) {
      id
      title
      filePath
      parentAlbumId
    }
  }
`

export interface PrincipalAlbumACLQueryData {
  principalAlbumACL: AlbumACLEntry[]
}

export interface PrincipalAlbumACLQueryVariables {
  userId?: string | null
  groupId?: string | null
}

export const PRINCIPAL_ALBUM_ACL_QUERY = gql`
  query principalAlbumACL($userId: ID, $groupId: ID) {
    principalAlbumACL(userId: $userId, groupId: $groupId) {
      id
      albumId
      allow
      deny
    }
  }
`

export interface AlbumAccessGrant {
  albumId: string
  source: string
  groupId?: string | null
  groupName?: string | null
  ruleAlbumId?: string | null
  inherited: boolean
}

export interface UserAlbumAccessQueryData {
  userAlbumAccess: AlbumAccessGrant[]
}

export interface UserAlbumAccessQueryVariables {
  userId: string
}

export const USER_ALBUM_ACCESS_QUERY = gql`
  query userAlbumAccess($userId: ID!) {
    userAlbumAccess(userId: $userId) {
      albumId
      source
      groupId
      groupName
      ruleAlbumId
      inherited
    }
  }
`
