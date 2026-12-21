import { useMutation } from '@apollo/client'
import React, {
  useState,
  useEffect,
  createRef,
  KeyboardEventHandler,
} from 'react'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { isNil } from '../../../helpers/utils'
import { TextField } from '../../../primitives/form/Input'
import { SettingsButton } from '../../SettingsPage/SettingsPanel'
import ActionIcon from '../../SettingsPage/SettingsIcons'
import { SettingsSectionIcon } from '../../../components/layout/settingsNavigation'
import {
  HIDDEN_FACES_QUERY,
  MY_FACES_QUERY,
  SET_GROUP_HIDDEN_MUTATION,
  SET_GROUP_LABEL_MUTATION,
} from '../PeoplePage'
import {
  setGroupHidden,
  setGroupHiddenVariables,
} from '../__generated__/setGroupHidden'
import {
  setGroupLabel,
  setGroupLabelVariables,
} from '../__generated__/setGroupLabel'
import DetachImageFacesModal from './DetachImageFacesModal'
import MergeFaceGroupsModal, {
  MergeFaceGroupsModalState,
} from './MergeFaceGroupsModal'
import MoveImageFacesModal from './MoveImageFacesModal'
import { singleFaceGroup_faceGroup } from './__generated__/singleFaceGroup'
import { useIsAdmin } from '../../../components/routes/AuthorizedRoute'

type FaceGroupTitleProps = {
  faceGroup?: singleFaceGroup_faceGroup
}

const FaceGroupTitle = ({ faceGroup }: FaceGroupTitleProps) => {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const isAdmin = useIsAdmin()
  const canManage = isAdmin === true

  const [editLabel, setEditLabel] = useState(false)
  const [inputValue, setInputValue] = useState(faceGroup?.label ?? '')
  const inputRef = createRef<HTMLInputElement>()
  const [mergeModalState, setMergeModalState] = useState(
    MergeFaceGroupsModalState.Closed
  )
  const [moveModalOpen, setMoveModalOpen] = useState(false)
  const [detachModalOpen, setDetachModalOpen] = useState(false)

  const [setGroupLabel, { loading: setLabelLoading }] = useMutation<
    setGroupLabel,
    setGroupLabelVariables
  >(SET_GROUP_LABEL_MUTATION)

  const [setGroupHidden, { loading: setHiddenLoading }] = useMutation<
    setGroupHidden,
    setGroupHiddenVariables
  >(SET_GROUP_HIDDEN_MUTATION, {
    refetchQueries: [{ query: MY_FACES_QUERY }, { query: HIDDEN_FACES_QUERY }],
  })

  const toggleHidden = async () => {
    if (!faceGroup) return
    const hidden = !faceGroup.hidden
    try {
      await setGroupHidden({
        variables: {
          groupID: faceGroup.id,
          hidden,
        },
      })
    } catch {
      return
    }
    if (hidden) {
      navigate('/people', { state: { hiddenGroupID: faceGroup.id } })
    }
  }

  const resetLabel = () => {
    setInputValue(faceGroup?.label ?? '')
    setEditLabel(false)
  }

  useEffect(() => {
    if (inputRef.current) {
      inputRef.current.focus()
    }
  }, [inputRef])

  useEffect(() => {
    if (!setLabelLoading) {
      resetLabel()
    }
  }, [setLabelLoading])

  const onKeyDown: KeyboardEventHandler<HTMLInputElement> = e => {
    if (e.key == 'Escape') {
      resetLabel()
      return
    }
  }

  let title
  if (!canManage || !editLabel) {
    title = (
      <>
        <h1
          className={`text-2xl font-bold tracking-tight sm:text-3xl ${
            faceGroup?.label
              ? 'text-gray-900 dark:text-dark-text'
              : 'text-gray-600 dark:text-gray-400'
          }`}
        >
          {faceGroup?.label ??
            t('people_page.face_group.unlabeled_person', 'Unlabeled person')}
        </h1>
      </>
    )
  } else {
    title = (
      <>
        <TextField
          loading={setLabelLoading}
          ref={inputRef}
          placeholder={t('people_page.face_group.label_placeholder', 'Label')}
          action={() => {
            if (isNil(faceGroup))
              throw new Error('Expected faceGroup to be defined')

            setGroupLabel({
              variables: {
                groupID: faceGroup.id,
                label: inputValue ? inputValue : null,
              },
            })
          }}
          value={inputValue}
          onKeyDown={onKeyDown}
          onChange={e => setInputValue(e.target.value)}
          onBlur={() => {
            resetLabel()
          }}
        />
      </>
    )
  }

  let modals = null
  if (faceGroup && canManage) {
    modals = (
      <>
        <MergeFaceGroupsModal
          state={mergeModalState}
          setState={setMergeModalState}
          preselectedDestinationFaceGroup={faceGroup}
          refetchQueries={[
            {
              query: MY_FACES_QUERY,
            },
          ]}
        />
        <MoveImageFacesModal
          open={moveModalOpen}
          setOpen={setMoveModalOpen}
          faceGroup={faceGroup}
        />
        <DetachImageFacesModal
          open={detachModalOpen}
          setOpen={setDetachModalOpen}
          faceGroup={faceGroup}
        />
      </>
    )
  }

  return (
    <>
      <div>
        <div className="mb-2">{title}</div>
        {canManage && faceGroup?.hidden && (
          <div
            role="status"
            className="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200"
          >
            {t(
              'people_page.face_group.hidden_notice',
              'This person is hidden from People and face recognition. Use Restore to show them again.'
            )}
          </div>
        )}
        {canManage && (
          <div className="mb-6 flex flex-wrap items-center gap-2">
            <SettingsButton variant="ghost" onClick={() => setEditLabel(true)}>
              <ActionIcon name="edit" />
              {t('people_page.action_label.change_label', 'Change label')}
            </SettingsButton>
            <SettingsButton
              variant="ghost"
              onClick={() =>
                setMergeModalState(MergeFaceGroupsModalState.SelectDestination)
              }
            >
              <SettingsSectionIcon name="users" className="h-4 w-4" />
              {t('people_page.action_label.merge_face', 'Merge face')}
            </SettingsButton>
            <SettingsButton
              variant="ghost"
              onClick={() => setDetachModalOpen(true)}
            >
              {t('people_page.action_label.detach_images', 'Detach images')}
            </SettingsButton>
            <SettingsButton
              variant="ghost"
              onClick={() => setMoveModalOpen(true)}
            >
              {t('people_page.action_label.move_faces', 'Move faces')}
            </SettingsButton>
            <SettingsButton
              variant="ghost"
              disabled={!faceGroup || setHiddenLoading}
              onClick={() => {
                void toggleHidden()
              }}
            >
              {faceGroup?.hidden
                ? t('people_page.action_label.restore', 'Restore')
                : t('people_page.action_label.hide', 'Hide')}
            </SettingsButton>
          </div>
        )}
      </div>
      {modals}
    </>
  )
}

export default FaceGroupTitle
