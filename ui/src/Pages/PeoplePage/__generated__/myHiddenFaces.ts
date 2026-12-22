/* tslint:disable */
/* eslint-disable */
// @generated
// This file was automatically generated and should not be edited.

// ====================================================
// GraphQL query operation: myHiddenFaces
// ====================================================

export interface myHiddenFaces_myHiddenFaceGroups_avatarImageFace_rectangle {
  __typename: 'FaceRectangle'
  minX: number
  maxX: number
  minY: number
  maxY: number
}

export interface myHiddenFaces_myHiddenFaceGroups_avatarImageFace_media_thumbnail {
  __typename: 'MediaURL'
  /**
   * URL for previewing the image
   */
  url: string
  /**
   * Width of the image in pixels
   */
  width: number
  /**
   * Height of the image in pixels
   */
  height: number
}

export interface myHiddenFaces_myHiddenFaceGroups_avatarImageFace_media {
  __typename: 'Media'
  id: string
  title: string
  /**
   * URL to display the media in a smaller resolution
   */
  thumbnail: myHiddenFaces_myHiddenFaceGroups_avatarImageFace_media_thumbnail | null
}

export interface myHiddenFaces_myHiddenFaceGroups_avatarImageFace {
  __typename: 'ImageFace'
  id: string
  /**
   * A bounding box of where on the image the face is present
   */
  rectangle: myHiddenFaces_myHiddenFaceGroups_avatarImageFace_rectangle
  /**
   * A reference to the image the face appears on
   */
  media: myHiddenFaces_myHiddenFaceGroups_avatarImageFace_media
}

export interface myHiddenFaces_myHiddenFaceGroups_imageFaces_rectangle {
  __typename: 'FaceRectangle'
  minX: number
  maxX: number
  minY: number
  maxY: number
}

export interface myHiddenFaces_myHiddenFaceGroups_imageFaces_media_thumbnail {
  __typename: 'MediaURL'
  /**
   * URL for previewing the image
   */
  url: string
  /**
   * Width of the image in pixels
   */
  width: number
  /**
   * Height of the image in pixels
   */
  height: number
}

export interface myHiddenFaces_myHiddenFaceGroups_imageFaces_media {
  __typename: 'Media'
  id: string
  title: string
  /**
   * URL to display the media in a smaller resolution
   */
  thumbnail: myHiddenFaces_myHiddenFaceGroups_imageFaces_media_thumbnail | null
}

export interface myHiddenFaces_myHiddenFaceGroups_imageFaces {
  __typename: 'ImageFace'
  id: string
  /**
   * A bounding box of where on the image the face is present
   */
  rectangle: myHiddenFaces_myHiddenFaceGroups_imageFaces_rectangle
  /**
   * A reference to the image the face appears on
   */
  media: myHiddenFaces_myHiddenFaceGroups_imageFaces_media
}

export interface myHiddenFaces_myHiddenFaceGroups {
  __typename: 'FaceGroup'
  id: string
  /**
   * The name of the person
   */
  label: string | null
  /**
   * The total number of images in this collection
   */
  imageFaceCount: number
  /**
   * The face chosen as the avatar of this face group
   */
  avatarImageFace: myHiddenFaces_myHiddenFaceGroups_avatarImageFace | null
  imageFaces: myHiddenFaces_myHiddenFaceGroups_imageFaces[]
}

export interface myHiddenFaces {
  /**
   * Get a list of hidden `FaceGroup`s for the logged in user
   */
  myHiddenFaceGroups: myHiddenFaces_myHiddenFaceGroups[]
}

export interface myHiddenFacesVariables {
  limit?: number | null
  offset?: number | null
}
