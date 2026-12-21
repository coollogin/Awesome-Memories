/* tslint:disable */
/* eslint-disable */
// @generated
// This file was automatically generated and should not be edited.

// ====================================================
// GraphQL query operation: currentUserQuery
// ====================================================

export interface currentUserQuery_myUser {
  __typename: 'User'
  id: string
  username: string
}

export interface currentUserQuery {
  /**
   * Information about the currently logged in user
   */
  myUser: currentUserQuery_myUser
}
