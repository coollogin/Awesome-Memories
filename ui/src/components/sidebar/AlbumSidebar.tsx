import React, { useContext } from 'react'
import { useQuery, gql } from '@apollo/client'
import { SidebarAlbumShare } from './Sharing'
import { useTranslation } from 'react-i18next'
import SidebarHeader from './SidebarHeader'
import {
  getAlbumSidebar,
  getAlbumSidebarVariables,
} from './__generated__/getAlbumSidebar'
import { SidebarAlbumCover } from './AlbumCovers'
import SidebarAlbumDownload from './SidebarDownloadAlbum'
import { useAlbumPermissions } from '../albumACL/aclQueries'
import { SidebarContext } from './Sidebar'
import { SidebarSection } from './SidebarComponents'
import { SettingsButton } from '../../Pages/SettingsPage/SettingsPanel'
import { useIsAdmin } from '../routes/AuthorizedRoute'
import useURLParameters from '../../hooks/useURLParameters'
import AlbumFaceRecognitionSection from './AlbumFaceRecognitionSection'

export const albumQuery = gql`
  query getAlbumSidebar($id: ID!) {
    album(id: $id) {
      id
      title
    }
  }
`

type AlbumSidebarProps = {
  albumId: string
}

const AlbumSidebar = ({ albumId }: AlbumSidebarProps) => {
  const { t } = useTranslation()
  const { loading, error, data } = useQuery<
    getAlbumSidebar,
    getAlbumSidebarVariables
  >(albumQuery, {
    variables: { id: albumId },
  })
  const { can } = useAlbumPermissions(albumId)
  const canShare = can('share') || can('manage')
  const canDownload = can('download')
  const isAdmin = useIsAdmin()
  const urlParams = useURLParameters()
  const { updateSidebar } = useContext(SidebarContext)

  if (loading) return <div>{t('general.loading.default', 'Loading...')}</div>
  if (error) return <div>{error.message}</div>

  return (
    <div className="min-h-full bg-gray-50 dark:bg-dark-bg">
      <SidebarHeader
        title={
          data?.album.title ??
          t('sidebar.album.title_placeholder', 'Album title')
        }
      />
      <div className="px-3 pb-6 pt-3">
        {isAdmin && (
          <>
            <SidebarSection
              id="sidebar-album-acl"
              title={t('album_acl.title', 'Album access')}
              icon="access"
              tone="violet"
            >
              <SettingsButton
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  urlParams.setParam('panel', 'acl')
                  updateSidebar(null)
                }}
              >
                {t('album_acl.open', 'Manage album access')}
              </SettingsButton>
            </SidebarSection>
            <SidebarSection
              id="sidebar-album-face-recognition"
              title={t('album_face_recognition.title', 'Face recognition')}
              icon="faces"
              tone="emerald"
            >
              <AlbumFaceRecognitionSection albumId={albumId} />
            </SidebarSection>
          </>
        )}
        {canShare && <SidebarAlbumShare id={albumId} />}
        <SidebarAlbumCover id={albumId} />
        <SidebarAlbumDownload albumID={albumId} canDownload={canDownload} />
      </div>
    </div>
  )
}

export default AlbumSidebar
