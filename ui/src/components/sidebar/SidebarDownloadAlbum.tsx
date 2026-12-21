import React from 'react'
import { useTranslation } from 'react-i18next'
import urlJoin from 'url-join'
import { API_ENDPOINT } from '../../apolloClient'
import { SidebarSection } from './SidebarComponents'
import SidebarTable from './SidebarTable'

type SidebarAlbumDownladProps = {
  albumID: string
  canDownload?: boolean
}

const SidebarAlbumDownload = ({
  albumID,
  canDownload = true,
}: SidebarAlbumDownladProps) => {
  const { t } = useTranslation()

  const downloads = [
    {
      title: t('sidebar.album.download.thumbnails.title', 'Thumbnails'),
      description: t(
        'sidebar.album.download.thumbnails.description',
        'Low resolution images, no videos'
      ),
      purpose: 'thumbnail,video-thumbnail',
    },
    {
      title: t(
        'sidebar.album.download.high-resolutions.title',
        'High resolutions'
      ),
      description: t(
        'sidebar.album.download.high-resolutions.description',
        'High resolution jpegs of RAW images'
      ),
      purpose: 'high-res',
    },
    {
      title: t('sidebar.album.download.originals.title', 'Originals'),
      description: t(
        'sidebar.album.download.originals.description',
        'The original images and videos'
      ),
      purpose: 'original',
    },
    {
      title: t('sidebar.album.download.web-videos.title', 'Converted videos'),
      description: t(
        'sidebar.album.download.web-videos.description',
        'Videos that have been optimized for web'
      ),
      purpose: 'video-web',
    },
  ]

  const downloadRows = downloads
    .filter(x => x.purpose !== 'original' || canDownload)
    .map(x => (
      <SidebarTable.Row
        key={x.purpose}
        onClick={() =>
          (location.href = urlJoin(
            API_ENDPOINT,
            'download/album',
            albumID,
            x.purpose
          ))
        }
        tabIndex={0}
      >
        <td className="pl-4 py-2.5">{`${x.title}`}</td>
        <td className="pr-4 py-2.5 text-xs text-gray-500 dark:text-gray-400">{`${x.description}`}</td>
      </SidebarTable.Row>
    ))

  return (
    <SidebarSection
      id="sidebar-album-download"
      title={t('sidebar.download.title', 'Download')}
      icon="download"
      tone="slate"
      flush
    >
      <SidebarTable.Table>
        <SidebarTable.Head>
          <SidebarTable.HeadRow>
            <th className="px-4 py-2.5" colSpan={2}>
              {t('sidebar.download.table_columns.name', 'Name')}
            </th>
          </SidebarTable.HeadRow>
        </SidebarTable.Head>
        <tbody>{downloadRows}</tbody>
      </SidebarTable.Table>
    </SidebarSection>
  )
}

export default SidebarAlbumDownload
