import React, { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router-dom'
import FaceCircleImage from '../../../Pages/PeoplePage/FaceCircleImage'
import { SidebarSection } from '../SidebarComponents'
import { MediaSidebarMedia, SIDEBAR_MEDIA_QUERY } from './MediaSidebar'
import { sidebarMediaQuery_media_faces } from './__generated__/sidebarMediaQuery'

import { ReactComponent as PeopleDotsIcon } from './icons/peopleDotsIcon.svg'
import { Menu } from '@headlessui/react'
import { settingsButtonClass } from '../../../Pages/SettingsPage/SettingsPanel'
import { ArrowPopoverPanel } from '../Sharing'
import { isNil, tailwindClassNames } from '../../../helpers/utils'
import MergeFaceGroupsModal, {
  MergeFaceGroupsModalState,
} from '../../../Pages/PeoplePage/SingleFaceGroup/MergeFaceGroupsModal'
import { useDetachImageFaces } from '../../../Pages/PeoplePage/SingleFaceGroup/DetachImageFacesModal'
import MoveImageFacesModal from '../../../Pages/PeoplePage/SingleFaceGroup/MoveImageFacesModal'
import { FaceDetails } from '../../../Pages/PeoplePage/PeoplePage'
import { useIsAdmin } from '../../routes/AuthorizedRoute'

type PersonMoreMenuItemProps = {
  label: string
  className?: string
  onClick(): void
}

const PersonMoreMenuItem = ({
  label,
  className,
  onClick,
}: PersonMoreMenuItemProps) => {
  return (
    <Menu.Item>
      {({ active }) => (
        <button
          onClick={onClick}
          className={tailwindClassNames(
            `block w-full whitespace-normal rounded-lg px-2.5 py-1.5 text-left text-xs font-medium transition-colors ${
              active
                ? 'bg-gray-100 text-gray-900 dark:bg-dark-bg dark:text-dark-text'
                : 'text-gray-700 dark:text-gray-300'
            }`,
            className
          )}
        >
          {label}
        </button>
      )}
    </Menu.Item>
  )
}

type PersonMoreMenuProps = {
  face: sidebarMediaQuery_media_faces
  setChangeLabel: React.Dispatch<React.SetStateAction<boolean>>
  className?: string
  menuFlipped: boolean
}

const PersonMoreMenu = ({
  menuFlipped,
  face,
  setChangeLabel,
  className,
}: PersonMoreMenuProps) => {
  const { t } = useTranslation()

  const [mergeModalState, setMergeModalState] = useState(
    MergeFaceGroupsModalState.Closed
  )
  const [moveModalOpen, setMoveModalOpen] = useState(false)

  const refetchQueries = [
    {
      query: SIDEBAR_MEDIA_QUERY,
      variables: {
        id: face.media.id,
      },
    },
  ]

  const navigate = useNavigate()
  const detachImageFaceMutation = useDetachImageFaces({
    refetchQueries,
  })

  const modals = (
    <>
      <MergeFaceGroupsModal
        preselectedDestinationFaceGroup={face.faceGroup}
        state={mergeModalState}
        setState={setMergeModalState}
        refetchQueries={refetchQueries}
      />
      <MoveImageFacesModal
        faceGroup={{ imageFaces: [], hidden: false, ...face.faceGroup }}
        open={moveModalOpen}
        setOpen={setMoveModalOpen}
        preselectedImageFaces={[face]}
      />
    </>
  )

  const detachImageFace = () => {
    if (
      !confirm(
        t(
          'sidebar.people.confirm_image_detach',
          'Are you sure you want to detach this image?'
        )
      )
    )
      return
    detachImageFaceMutation([face]).then(({ data }) => {
      if (isNil(data)) throw new Error('Expected data not to be null')
      navigate(`/people/${data.detachImageFaces.id}`)
    })
  }

  return (
    <>
      <Menu
        as="div"
        className={tailwindClassNames('relative inline-block', className)}
      >
        <Menu.Button
          className={settingsButtonClass('subtle', 'sm', 'h-8 w-8 p-0')}
        >
          <PeopleDotsIcon className="h-4 w-4 text-gray-500 dark:text-gray-400" />
        </Menu.Button>
        <Menu.Items className="">
          <ArrowPopoverPanel width={120} flipped={menuFlipped}>
            <PersonMoreMenuItem
              onClick={() => setChangeLabel(true)}
              label={t('people_page.action_label.change_label', 'Change label')}
            />
            <PersonMoreMenuItem
              onClick={() =>
                setMergeModalState(MergeFaceGroupsModalState.SelectDestination)
              }
              label={t('sidebar.people.action_label.merge_face', 'Merge face')}
            />
            <PersonMoreMenuItem
              onClick={() => detachImageFace()}
              label={t(
                'sidebar.people.action_label.detach_image',
                'Detach image'
              )}
            />
            <PersonMoreMenuItem
              onClick={() => setMoveModalOpen(true)}
              label={t('sidebar.people.action_label.move_face', 'Move face')}
            />
          </ArrowPopoverPanel>
        </Menu.Items>
      </Menu>
      {modals}
    </>
  )
}

type MediaSidebarFaceProps = {
  face: sidebarMediaQuery_media_faces
  menuFlipped: boolean
  canManage: boolean
}

const MediaSidebarPerson = ({
  face,
  menuFlipped,
  canManage,
}: MediaSidebarFaceProps) => {
  const [changeLabel, setChangeLabel] = useState(false)

  return (
    <li className="flex flex-col items-center">
      <Link to={`/people/${face.faceGroup.id}`}>
        <FaceCircleImage imageFace={face} selectable={true} size="92px" />
      </Link>
      <div className="mt-1 whitespace-nowrap">
        <FaceDetails
          className="text-sm max-w-[80px] align-middle"
          textFieldClassName="w-[100px]"
          group={face.faceGroup}
          editLabel={changeLabel}
          setEditLabel={setChangeLabel}
          canEdit={canManage}
        />
        {canManage && !changeLabel && (
          <PersonMoreMenu
            menuFlipped={menuFlipped}
            className="pl-0.5"
            face={face}
            setChangeLabel={setChangeLabel}
          />
        )}
      </div>
    </li>
  )
}

type MediaSidebarFacesProps = {
  media: MediaSidebarMedia
}

const MediaSidebarPeople = ({ media }: MediaSidebarFacesProps) => {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()
  const canManage = isAdmin === true

  const faceElms = (media.faces ?? [])
    .filter(face => canManage || face.faceGroup.label !== null)
    .map((face, i) => (
      <MediaSidebarPerson
        key={face.id}
        face={face}
        menuFlipped={i % 3 == 0}
        canManage={canManage}
      />
    ))

  if (faceElms.length == 0) return null

  return (
    <SidebarSection
      id="sidebar-media-people"
      title={t('sidebar.people.title', 'People')}
      icon="people"
      tone="blue"
    >
      <ul className="grid grid-cols-3 gap-3">{faceElms}</ul>
    </SidebarSection>
  )
}

export default MediaSidebarPeople
