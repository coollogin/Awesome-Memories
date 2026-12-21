import { gql } from '@apollo/client'

export interface GroupMemberData {
  id: string
  username: string
}

export interface GroupData {
  id: string
  name: string
  description?: string | null
  members: GroupMemberData[]
  createdAt: string
  updatedAt: string
}

export interface GroupsQueryData {
  groups: GroupData[]
  user: GroupMemberData[]
}

export const GROUPS_QUERY = gql`
  query settingsGroupsQuery {
    groups {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
    user {
      id
      username
    }
  }
`

export interface CreateGroupMutationData {
  createGroup: GroupData
}

export interface CreateGroupMutationVariables {
  name: string
  description?: string | null
}

export const CREATE_GROUP_MUTATION = gql`
  mutation createGroup($name: String!, $description: String) {
    createGroup(name: $name, description: $description) {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
  }
`

export interface UpdateGroupMutationData {
  updateGroup: GroupData
}

export interface UpdateGroupMutationVariables {
  id: string
  name?: string | null
  description?: string | null
}

export const UPDATE_GROUP_MUTATION = gql`
  mutation updateGroup($id: ID!, $name: String, $description: String) {
    updateGroup(id: $id, name: $name, description: $description) {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
  }
`

export interface DeleteGroupMutationData {
  deleteGroup: GroupData
}

export interface DeleteGroupMutationVariables {
  id: string
}

export const DELETE_GROUP_MUTATION = gql`
  mutation deleteGroup($id: ID!) {
    deleteGroup(id: $id) {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
  }
`

export interface AddUserToGroupMutationData {
  addUserToGroup: GroupData
}

export interface AddUserToGroupMutationVariables {
  groupId: string
  userId: string
}

export const ADD_USER_TO_GROUP_MUTATION = gql`
  mutation addUserToGroup($groupId: ID!, $userId: ID!) {
    addUserToGroup(groupId: $groupId, userId: $userId) {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
  }
`

export interface RemoveUserFromGroupMutationData {
  removeUserFromGroup: GroupData
}

export interface RemoveUserFromGroupMutationVariables {
  groupId: string
  userId: string
}

export const REMOVE_USER_FROM_GROUP_MUTATION = gql`
  mutation removeUserFromGroup($groupId: ID!, $userId: ID!) {
    removeUserFromGroup(groupId: $groupId, userId: $userId) {
      id
      name
      description
      members {
        id
        username
      }
      createdAt
      updatedAt
    }
  }
`
