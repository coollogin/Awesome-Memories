import React, { createRef, useEffect, useState } from 'react'
import { gql, useMutation, useQuery } from '@apollo/client'
import Layout from '../../components/layout/Layout'
import styled from 'styled-components'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import SingleFaceGroup from './SingleFaceGroup/SingleFaceGroup'
import { TextField } from '../../primitives/form/Input'
import FaceCircleImage from './FaceCircleImage'
import useScrollPagination from '../../hooks/useScrollPagination'
import PaginateLoader from '../../components/PaginateLoader'
import { useTranslation } from 'react-i18next'
import { SettingsButton } from '../SettingsPage/SettingsPanel'
import ActionIcon from '../SettingsPage/SettingsIcons'
import { SettingsSectionIcon } from '../../components/layout/settingsNavigation'
import {
  setGroupLabel,
  setGroupLabelVariables,
} from './__generated__/setGroupLabel'
import {
  setGroupHidden,
  setGroupHiddenVariables,
} from './__generated__/setGroupHidden'
import {
  myFaces,
  myFacesVariables,
  myFaces_myFaceGroups,
} from './__generated__/myFaces'
import {
  myHiddenFaces,
  myHiddenFacesVariables,
} from './__generated__/myHiddenFaces'
import { recognizeUnlabeledFaces } from './__generated__/recognizeUnlabeledFaces'
import { isNil, tailwindClassNames } from '../../helpers/utils'
import classNames from 'classnames'
import MergeFaceGroupsModal, {
  MergeFaceGroupsModalState,
} from './SingleFaceGroup/MergeFaceGroupsModal'
import { useIsAdmin } from '../../components/routes/AuthorizedRoute'

export const MY_FACES_QUERY = gql`
  query myFaces($limit: Int, $offset: Int) {
    myFaceGroups(paginate: { limit: $limit, offset: $offset }) {
      id
      label
      imageFaceCount
      avatarImageFace {
        id
        rectangle {
          minX
          maxX
          minY
          maxY
        }
        media {
          id
          title
          thumbnail {
            url
            width
            height
          }
        }
      }
      imageFaces(paginate: { limit: 1 }) {
        id
        rectangle {
          minX
          maxX
          minY
          maxY
        }
        media {
          id
          title
          thumbnail {
            url
            width
            height
          }
        }
      }
    }
  }
`

export const SET_GROUP_LABEL_MUTATION = gql`
  mutation setGroupLabel($groupID: ID!, $label: String) {
    setFaceGroupLabel(faceGroupID: $groupID, label: $label) {
      id
      label
    }
  }
`

export const HIDDEN_FACES_QUERY = gql`
  query myHiddenFaces($limit: Int, $offset: Int) {
    myHiddenFaceGroups(paginate: { limit: $limit, offset: $offset }) {
      id
      label
      imageFaceCount
      avatarImageFace {
        id
        rectangle {
          minX
          maxX
          minY
          maxY
        }
        media {
          id
          title
          thumbnail {
            url
            width
            height
          }
        }
      }
      imageFaces(paginate: { limit: 1 }) {
        id
        rectangle {
          minX
          maxX
          minY
          maxY
        }
        media {
          id
          title
          thumbnail {
            url
            width
            height
          }
        }
      }
    }
  }
`

export const SET_GROUP_HIDDEN_MUTATION = gql`
  mutation setGroupHidden($groupID: ID!, $hidden: Boolean!) {
    setFaceGroupHidden(faceGroupID: $groupID, hidden: $hidden) {
      id
      label
      hidden
    }
  }
`

export const RECOGNIZE_UNLABELED_FACES_MUTATION = gql`
  mutation recognizeUnlabeledFaces {
    recognizeUnlabeledFaces {
      id
    }
  }
`

type FaceDetailsWrapperProps = {
  labeled: boolean
  className?: string
} & React.DetailedHTMLProps<
  React.HTMLAttributes<HTMLSpanElement>,
  HTMLSpanElement
>

const FaceDetailsWrapperInner = ({
  labeled,
  children,
  className,
  ...otherProps
}: FaceDetailsWrapperProps) => (
  <span
    {...otherProps}
    className={classNames(
      className,
      `${labeled ? '' : 'text-gray-400 dark:text-gray-500'}`
    )}
  >
    {children}
  </span>
)

const FaceDetailsWrapper = styled(FaceDetailsWrapperInner)`
  &:hover,
  &:focus-visible {
    color: #2563eb;
  }
`

type FaceDetailsProps = {
  group: {
    __typename: 'FaceGroup'
    id: string
    label: string | null
    imageFaceCount: number
  }
  className?: string
  textFieldClassName?: string
  editLabel: boolean
  setEditLabel: React.Dispatch<React.SetStateAction<boolean>>
  canEdit?: boolean
}

export const FaceDetails = ({
  group,
  className,
  textFieldClassName,
  editLabel,
  setEditLabel,
  canEdit = false,
}: FaceDetailsProps) => {
  const { t } = useTranslation()
  const [inputValue, setInputValue] = useState(group.label ?? '')
  const inputRef = createRef<HTMLInputElement>()

  const [setGroupLabel, { loading }] = useMutation<
    setGroupLabel,
    setGroupLabelVariables
  >(SET_GROUP_LABEL_MUTATION, {
    variables: {
      groupID: group.id,
    },
  })

  const resetLabel = () => {
    setInputValue(group.label ?? '')
    setEditLabel(false)
  }

  useEffect(() => {
    inputRef.current?.focus()
  }, [inputRef])

  useEffect(() => {
    if (!loading) {
      resetLabel()
    }
  }, [loading])

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key == 'Escape') {
      resetLabel()
      return
    }
  }

  let label
  if (!canEdit) {
    label = (
      <span
        className={tailwindClassNames(
          className,
          'whitespace-nowrap inline-block overflow-hidden overflow-clip',
          !group.label && 'text-gray-400 dark:text-gray-500'
        )}
      >
        <FaceImagesCount>{group.imageFaceCount}</FaceImagesCount>
        <span>
          {group.label ?? t('people_page.face_group.unlabeled', 'Unlabeled')}
        </span>
      </span>
    )
  } else if (!editLabel) {
    label = (
      <FaceDetailsWrapper
        className={tailwindClassNames(
          className,
          'whitespace-nowrap inline-block overflow-hidden overflow-clip'
        )}
        labeled={!!group.label}
        onClick={() => setEditLabel(true)}
      >
        <FaceImagesCount>{group.imageFaceCount}</FaceImagesCount>
        <button className="">
          {group.label ?? t('people_page.face_group.unlabeled', 'Unlabeled')}
        </button>
        {/* <EditIcon name="pencil" /> */}
      </FaceDetailsWrapper>
    )
  } else {
    label = (
      <FaceDetailsWrapper className={className} labeled={!!group.label}>
        <TextField
          className={textFieldClassName}
          loading={loading}
          ref={inputRef}
          // size="mini"
          placeholder={t('people_page.face_group.label_placeholder', 'Label')}
          // icon="arrow right"
          value={inputValue}
          action={() =>
            setGroupLabel({
              variables: {
                groupID: group.id,
                label: inputValue == '' ? null : inputValue,
              },
            })
          }
          onKeyDown={onKeyDown}
          onChange={e => setInputValue(e.target.value)}
          onBlur={() => {
            resetLabel()
          }}
        />
      </FaceDetailsWrapper>
    )
  }

  return label
}

const FaceImagesCount = styled.span.attrs({
  className:
    'bg-gray-100 text-gray-900 dark:bg-gray-400 dark:text-black text-sm px-1 mr-2 rounded-md',
})``

type FaceGroupProps = {
  group: myFaces_myFaceGroups
  hidden?: boolean
  canEdit?: boolean
  canHide?: boolean
  frameless?: boolean
}

export const FaceGroup = ({
  group,
  hidden = false,
  canEdit = false,
  canHide = false,
  frameless = false,
}: FaceGroupProps) => {
  const { t } = useTranslation()
  const previewFace = group.avatarImageFace ?? group.imageFaces[0]
  const [editLabel, setEditLabel] = useState(false)

  const [setGroupHidden, { loading: hiding }] = useMutation<
    setGroupHidden,
    setGroupHiddenVariables
  >(SET_GROUP_HIDDEN_MUTATION, {
    variables: {
      groupID: group.id,
      hidden: !hidden,
    },
    refetchQueries: [{ query: MY_FACES_QUERY }, { query: HIDDEN_FACES_QUERY }],
  })

  return (
    <div
      className={classNames(
        'flex w-[174px] flex-col items-center',
        !frameless &&
          'rounded-2xl border border-gray-200 bg-white p-3 shadow-sm transition-colors hover:border-blue-200 dark:border-dark-border dark:bg-dark-bg2 dark:hover:border-blue-500/40'
      )}
    >
      <Link to={`/people/${group.id}`}>
        <FaceCircleImage imageFace={previewFace} selectable />
      </Link>
      <FaceDetails
        className={classNames(
          'block text-center w-full mt-3',
          canEdit && 'cursor-pointer'
        )}
        textFieldClassName="w-[140px]"
        group={group}
        editLabel={editLabel}
        setEditLabel={setEditLabel}
        canEdit={canEdit}
      />
      {canHide && (
        <SettingsButton
          variant="subtle"
          size="sm"
          disabled={hiding}
          onClick={() => setGroupHidden()}
          className="mt-2 w-full"
        >
          {hidden
            ? t('people_page.action_label.restore', 'Restore')
            : t('people_page.action_label.hide', 'Hide')}
        </SettingsButton>
      )}
    </div>
  )
}

const FaceGroupsWrapper = styled.div.attrs({
  className: 'flex flex-wrap gap-3 mt-6',
})``

type CollapsibleSectionProps = {
  title: string
  count: number
  defaultOpen?: boolean
  children: React.ReactNode
}

const CollapsibleSection = ({
  title,
  count,
  defaultOpen = false,
  children,
}: CollapsibleSectionProps) => {
  const [open, setOpen] = useState(defaultOpen)

  return (
    <section className="mt-6">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(open => !open)}
        className="flex w-full items-center gap-2 rounded-xl border border-gray-200 bg-white px-3.5 py-2.5 text-left text-sm font-semibold text-gray-900 shadow-sm outline-none transition-colors hover:border-blue-200 focus-visible:ring-2 focus-visible:ring-blue-400 dark:border-dark-border dark:bg-dark-bg2 dark:text-dark-text dark:hover:border-blue-500/40"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
          className={classNames(
            'h-4 w-4 flex-shrink-0 text-gray-400 transition-transform dark:text-gray-500',
            open && 'rotate-90'
          )}
        >
          <path d="m9 6 6 6-6 6" />
        </svg>
        <span>{title}</span>
        <span className="ml-auto rounded-full bg-gray-100 px-2 py-0.5 text-xs font-semibold text-gray-600 dark:bg-dark-bg dark:text-gray-300">
          {count}
        </span>
      </button>
      {open && <FaceGroupsWrapper>{children}</FaceGroupsWrapper>}
    </section>
  )
}

/**
 * Renders a page that shows a gallery of all people
 */
export const PeoplePage = () => {
  const { t } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const isAdmin = useIsAdmin()
  const canManage = isAdmin === true
  const [hiddenGroupID] = useState(() => {
    const state = location.state as { hiddenGroupID?: string } | null
    return state?.hiddenGroupID ?? null
  })
  const visibilityQueryOptions = hiddenGroupID
    ? { fetchPolicy: 'network-only' as const }
    : {}

  useEffect(() => {
    const state = location.state as { hiddenGroupID?: string } | null
    if (state?.hiddenGroupID) {
      navigate(location.pathname, { replace: true, state: null })
    }
  }, [location.pathname, location.state, navigate])

  const { data, error, loading, fetchMore, refetch } = useQuery<
    myFaces,
    myFacesVariables
  >(MY_FACES_QUERY, {
    variables: {
      limit: 50,
      offset: 0,
    },
    ...visibilityQueryOptions,
  })

  const { data: hiddenData } = useQuery<myHiddenFaces, myHiddenFacesVariables>(
    HIDDEN_FACES_QUERY,
    {
      variables: {
        limit: 50,
        offset: 0,
      },
      skip: !canManage,
      ...visibilityQueryOptions,
    }
  )

  const [mergeModalState, setMergeModalState] = useState(
    MergeFaceGroupsModalState.Closed
  )

  const [
    recognizeUnlabeled,
    {
      loading: recognizeUnlabeledLoading,
      error: recognizeUnlabeledError,
      data: recognizeUnlabeledData,
    },
  ] = useMutation<recognizeUnlabeledFaces>(RECOGNIZE_UNLABELED_FACES_MUTATION)

  const handleRecognizeUnlabeled = async () => {
    try {
      await recognizeUnlabeled()
      await refetch()
    } catch {
      // Mutation and query errors are rendered from Apollo hook state.
    }
  }

  const { containerElem, finished: finishedLoadingMore } =
    useScrollPagination<myFaces>({
      loading,
      fetchMore,
      data,
      getItems: data => data.myFaceGroups,
    })

  if (error) {
    return <div>{error.message}</div>
  }

  const labeledGroups = data
    ? data.myFaceGroups.filter(faceGroup => faceGroup.label !== null)
    : []
  const unlabeledGroups =
    canManage && data
      ? data.myFaceGroups.filter(faceGroup => faceGroup.label === null)
      : []
  const hiddenGroups: myFaces_myFaceGroups[] = canManage
    ? hiddenData?.myHiddenFaceGroups ?? []
    : []

  const labeledFaces = labeledGroups.map(faceGroup => (
    <FaceGroup
      key={faceGroup.id}
      group={faceGroup}
      canEdit={canManage}
      frameless
    />
  ))

  let modals = null
  if (canManage) {
    modals = (
      <MergeFaceGroupsModal
        state={mergeModalState}
        setState={setMergeModalState}
        refetchQueries={[
          {
            query: MY_FACES_QUERY,
          },
        ]}
      />
    )
  }

  return (
    <Layout title={t('title.people', 'People')}>
      {canManage && (
        <div className="mb-6 flex flex-wrap items-center gap-2">
          <SettingsButton
            variant="primary"
            disabled={recognizeUnlabeledLoading}
            onClick={() => {
              void handleRecognizeUnlabeled()
            }}
          >
            <ActionIcon name="scan" />
            {recognizeUnlabeledLoading
              ? t(
                  'people_page.recognize_unlabeled_faces_recognizing',
                  'Recognizing...'
                )
              : t(
                  'people_page.recognize_unlabeled_faces_button',
                  'Recognize unlabeled faces'
                )}
          </SettingsButton>
          <SettingsButton
            variant="ghost"
            onClick={() => {
              setMergeModalState(MergeFaceGroupsModalState.SelectDestination)
            }}
          >
            <SettingsSectionIcon name="users" className="h-4 w-4" />
            {t('people_page.action_label.merge_people', 'Merge face')}
          </SettingsButton>
        </div>
      )}

      {hiddenGroupID && canManage && (
        <div
          role="status"
          className="mb-4 rounded-xl border border-blue-200 bg-blue-50 px-3.5 py-2.5 text-sm text-blue-900 dark:border-blue-500/30 dark:bg-blue-500/10 dark:text-blue-200"
        >
          {t(
            'people_page.face_group.hidden_success',
            'Person hidden. You can restore them in the Hidden section.'
          )}
        </div>
      )}

      {canManage && !recognizeUnlabeledLoading && recognizeUnlabeledError && (
        <div
          role="alert"
          className="mb-4 rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
        >
          {t(
            'people_page.recognize_unlabeled_faces_error',
            'Could not recognize unlabeled faces. Please try again.'
          )}
        </div>
      )}
      {canManage &&
        !recognizeUnlabeledLoading &&
        !recognizeUnlabeledError &&
        recognizeUnlabeledData && (
          <div
            role="status"
            className="mb-4 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-sm text-emerald-900 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-200"
          >
            {t(
              'people_page.recognize_unlabeled_faces_success',
              'Recognized faces: {{count}}',
              {
                count: recognizeUnlabeledData.recognizeUnlabeledFaces.length,
              }
            )}
          </div>
        )}

      <FaceGroupsWrapper ref={containerElem}>{labeledFaces}</FaceGroupsWrapper>
      {unlabeledGroups.length > 0 && (
        <CollapsibleSection
          title={t('people_page.face_group.unlabeled_section', 'Unlabeled')}
          count={unlabeledGroups.length}
        >
          {unlabeledGroups.map(faceGroup => (
            <FaceGroup
              key={faceGroup.id}
              group={faceGroup}
              canHide={canManage}
            />
          ))}
        </CollapsibleSection>
      )}
      {hiddenGroups.length > 0 && (
        <CollapsibleSection
          title={t('people_page.face_group.hidden_section', 'Hidden')}
          count={hiddenGroups.length}
          defaultOpen={Boolean(hiddenGroupID)}
        >
          {hiddenGroups.map(faceGroup => (
            <FaceGroup
              key={faceGroup.id}
              group={faceGroup}
              hidden
              canEdit={canManage}
              canHide={canManage}
            />
          ))}
        </CollapsibleSection>
      )}
      <PaginateLoader
        active={!finishedLoadingMore && !loading}
        text={t('general.loading.paginate.faces', 'Loading more people')}
      />
      {modals}
    </Layout>
  )
}

/**
 * Renders a page for an individual person
 */
export const PersonPage = () => {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { person } = useParams()
  if (isNil(person))
    throw new Error('Expected `person` parameter to be defined')

  return (
    <Layout title={t('title.people', 'People')}>
      <div className="mb-4">
        <SettingsButton variant="ghost" onClick={() => navigate('/people')}>
          <ActionIcon name="arrow-left" />
          {t('people_page.action_label.back', 'Back')}
        </SettingsButton>
      </div>
      <SingleFaceGroup faceGroupID={person} />
    </Layout>
  )
}
