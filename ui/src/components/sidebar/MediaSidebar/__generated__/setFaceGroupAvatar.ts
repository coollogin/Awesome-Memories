/* tslint:disable */
/* eslint-disable */
// @generated
// This file was automatically generated and should not be edited.

// ====================================================
// GraphQL mutation operation: setFaceGroupAvatar
// ====================================================

export interface setFaceGroupAvatar_setFaceGroupAvatar_avatarImageFace {
  __typename: 'ImageFace'
  id: string
}

export interface setFaceGroupAvatar_setFaceGroupAvatar {
  __typename: 'FaceGroup'
  id: string
  /**
   * The face chosen as the avatar of this face group
   */
  avatarImageFace: setFaceGroupAvatar_setFaceGroupAvatar_avatarImageFace | null
}

export interface setFaceGroupAvatar {
  /**
   * Choose which face of a face group is used as its avatar
   */
  setFaceGroupAvatar: setFaceGroupAvatar_setFaceGroupAvatar
}

export interface setFaceGroupAvatarVariables {
  faceGroupID: string
  imageFaceID: string
}
