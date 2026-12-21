/* tslint:disable */
/* eslint-disable */
// @generated
// This file was automatically generated and should not be edited.

// ====================================================
// GraphQL mutation operation: setGroupHidden
// ====================================================

export interface setGroupHidden_setFaceGroupHidden {
  __typename: 'FaceGroup'
  id: string
  /**
   * The name of the person
   */
  label: string | null
  /**
   * Whether this face group is hidden from the People page and future recognition
   */
  hidden: boolean
}

export interface setGroupHidden {
  /**
   * Hide or restore a face group without deleting its faces
   */
  setFaceGroupHidden: setGroupHidden_setFaceGroupHidden
}

export interface setGroupHiddenVariables {
  groupID: string
  hidden: boolean
}
