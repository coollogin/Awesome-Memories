import React, { useEffect, useState } from 'react'
import {
  useMutation,
  useQuery,
  gql,
  useLazyQuery,
  DocumentNode,
} from '@apollo/client'
import copy from 'copy-to-clipboard'
import { useTranslation } from 'react-i18next'
import { Popover } from '@headlessui/react'
import {
  sidebareDeleteShare,
  sidebareDeleteShareVariables,
} from './__generated__/sidebareDeleteShare'
import {
  sidebarPhotoAddShare,
  sidebarPhotoAddShareVariables,
} from './__generated__/sidebarPhotoAddShare'
import {
  sidebarAlbumAddShare,
  sidebarAlbumAddShareVariables,
} from './__generated__/sidebarAlbumAddShare'
import {
  sidebarGetPhotoShares,
  sidebarGetPhotoSharesVariables,
  sidebarGetPhotoShares_media_shares,
} from './__generated__/sidebarGetPhotoShares'
import {
  sidebarGetAlbumShares,
  sidebarGetAlbumSharesVariables,
  sidebarGetAlbumShares_album_shares,
} from './__generated__/sidebarGetAlbumShares'
import { authToken } from '../../helpers/authentication'
import { SidebarSection } from './SidebarComponents'
import {
  SettingsButton,
  SettingsIconButton,
  settingsButtonClass,
} from '../../Pages/SettingsPage/SettingsPanel'

import { ReactComponent as LinkIcon } from './icons/shareLinkIcon.svg'
import { ReactComponent as CopyIcon } from './icons/shareCopyIcon.svg'
import { ReactComponent as DeleteIcon } from './icons/shareDeleteIcon.svg'
import { ReactComponent as MoreIcon } from './icons/shareMoreIcon.svg'
import { ReactComponent as AddIcon } from './icons/shareAddIcon.svg'
import Checkbox from '../../primitives/form/Checkbox'
import { TextField } from '../../primitives/form/Input'
import styled from 'styled-components'
import {
  sidebarProtectShare,
  sidebarProtectShareVariables,
} from './__generated__/sidebarProtectShare'
import {
  sidebarSetShareTokenLabel,
  sidebarSetShareTokenLabelVariables,
} from './__generated__/sidebarSetShareTokenLabel'
import DatePicker from 'react-datepicker'
import 'react-datepicker/dist/react-datepicker.css'
import dayjs from 'dayjs'

const SHARE_PHOTO_QUERY = gql`
  query sidebarGetPhotoShares($id: ID!) {
    media(id: $id) {
      id
      shares {
        id
        token
        label
        hasPassword
        expire
      }
    }
  }
`

export const SHARE_ALBUM_QUERY = gql`
  query sidebarGetAlbumShares($id: ID!) {
    album(id: $id) {
      id
      shares {
        id
        token
        label
        hasPassword
        expire
      }
    }
  }
`

const ADD_MEDIA_SHARE_MUTATION = gql`
  mutation sidebarPhotoAddShare($id: ID!, $password: String, $expire: Time) {
    shareMedia(mediaId: $id, password: $password, expire: $expire) {
      token
    }
  }
`

const ADD_ALBUM_SHARE_MUTATION = gql`
  mutation sidebarAlbumAddShare($id: ID!, $password: String, $expire: Time) {
    shareAlbum(albumId: $id, password: $password, expire: $expire) {
      token
    }
  }
`

const PROTECT_SHARE_MUTATION = gql`
  mutation sidebarProtectShare($token: String!, $password: String) {
    protectShareToken(token: $token, password: $password) {
      token
      hasPassword
    }
  }
`

export const SET_SHARE_LABEL_MUTATION = gql`
  mutation sidebarSetShareTokenLabel($token: String!, $label: String) {
    setShareTokenLabel(token: $token, label: $label) {
      token
      label
    }
  }
`

export const SET_EXPIRE_MUTATION = gql`
  mutation sidebarSetExpireShare($token: String!, $expire: Time) {
    setExpireShareToken(token: $token, expire: $expire) {
      token
    }
  }
`

const DELETE_SHARE_MUTATION = gql`
  mutation sidebareDeleteShare($token: String!) {
    deleteShareToken(token: $token) {
      token
    }
  }
`

export const ArrowPopoverPanel = styled.div.attrs({
  className:
    'absolute -top-3 bg-white dark:bg-dark-bg2 rounded-xl shadow-lg border border-gray-200 dark:border-dark-border z-10',
})<{ width: number; flipped?: boolean }>`
  width: ${({ width }) => width}px;

  ${({ flipped }) =>
    flipped
      ? `
      left: 32px;
        `
      : `
      right: 24px;
    `}

  &::after {
    content: '';
    position: absolute;
    top: 18px;
    width: 8px;
    height: 14px;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 8 14'%3E%3Cpolyline stroke-width='1' stroke='%23E2E2E2' fill='%23FFFFFF' points='1 0 7 7 1 14'%3E%3C/polyline%3E%3C/svg%3E");

    ${({ flipped }) =>
      flipped
        ? `
      left: -7px;
      transform: rotate(180deg);
        `
        : `
      right: -7px;
    `}
  }
`

type MorePopoverSectionPasswordProps = {
  share: sidebarGetAlbumShares_album_shares
  query: DocumentNode
  id: string
}

type MorePopoverSectionLabelProps = {
  share: sidebarGetAlbumShares_album_shares
  query: DocumentNode
  id: string
}

const MorePopoverSectionLabel = ({
  share,
  query,
  id,
}: MorePopoverSectionLabelProps) => {
  const { t } = useTranslation()
  const [label, setLabel] = useState(share.label ?? '')

  useEffect(() => {
    setLabel(share.label ?? '')
  }, [share.label])

  const [setShareLabel, { loading, error }] = useMutation<
    sidebarSetShareTokenLabel,
    sidebarSetShareTokenLabelVariables
  >(SET_SHARE_LABEL_MUTATION, {
    refetchQueries: [{ query, variables: { id } }],
    onError: () => undefined,
  })

  const submit = () => {
    setShareLabel({
      variables: {
        token: share.token,
        label: label.trim() || null,
      },
    })
  }

  return (
    <div className="px-4 py-3">
      <TextField
        label={t('sidebar.sharing.share_label', 'Share label')}
        placeholder={t(
          'sidebar.sharing.share_label_placeholder',
          'Family, client, website...'
        )}
        value={label}
        error={
          error
            ? t(
                'sidebar.sharing.share_label_update_error',
                'Could not update share label'
              )
            : undefined
        }
        fullWidth
        action={submit}
        loading={loading}
        onChange={event => setLabel(event.target.value)}
      />
    </div>
  )
}

const MorePopoverSectionPassword = ({
  share,
  query,
  id,
}: MorePopoverSectionPasswordProps) => {
  const [addingPassword, setAddingPassword] = useState(false)
  const activated = addingPassword || share.hasPassword

  const [passwordInputValue, setPasswordInputValue] = useState(
    share.hasPassword ? '**********' : ''
  )
  const [passwordHidden, setPasswordHidden] = useState(share.hasPassword)

  const [setPassword, { loading: setPasswordLoading }] = useMutation<
    sidebarProtectShare,
    sidebarProtectShareVariables
  >(PROTECT_SHARE_MUTATION, {
    refetchQueries: [{ query: query, variables: { id } }],
    onCompleted: data => {
      hidePassword(data.protectShareToken.hasPassword)
    },
    // refetchQueries: [{ query: query, variables: { id } }],
    variables: {
      token: share.token,
    },
  })

  const hidePassword = (hide: boolean) => {
    if (hide) {
      setPasswordInputValue('**********')
    }

    if (passwordHidden && !hide) {
      setPasswordInputValue('')
    }

    setPasswordHidden(hide)
  }

  const checkboxChange = () => {
    const enable = !activated
    setAddingPassword(enable)
    if (!enable) {
      setPassword({
        variables: {
          token: share.token,
          password: null,
        },
      })
      setPasswordInputValue('')
    }
  }

  const updatePasswordAction = () => {
    if (!passwordHidden && passwordInputValue != '') {
      setPassword({
        variables: {
          token: share.token,
          password: passwordInputValue,
        },
      })
    }
  }

  return (
    <div className="px-4 py-3">
      <Checkbox
        label="Password protected"
        checked={activated}
        onChange={checkboxChange}
      />
      <TextField
        disabled={!activated}
        type={passwordHidden ? 'password' : 'text'}
        value={passwordInputValue}
        className="w-full"
        wrapperClassName="mt-2"
        onKeyDown={event => {
          if (
            event.shiftKey ||
            event.altKey ||
            event.ctrlKey ||
            event.metaKey ||
            event.key == 'Enter' ||
            event.key == 'Tab' ||
            event.key == 'Escape'
          ) {
            return
          }

          hidePassword(false)
        }}
        onChange={event => {
          setPasswordInputValue(event.target.value)
        }}
        action={updatePasswordAction}
        loading={setPasswordLoading}
      />
    </div>
  )
}

type MorePopoverSectionExpirationProps = {
  share: sidebarGetAlbumShares_album_shares
  id: string
  query: DocumentNode
}

const MorePopoverSectionExpiration = ({
  share,
  id,
  query,
}: MorePopoverSectionExpirationProps) => {
  // Verify whether the backend response includes an expiration time
  // Set it to true if share.expire exists; otherwise,set it to false
  const [enabled, setEnabled] = useState(!!share.expire)
  useEffect(() => {
    setEnabled(!!share.expire)
    setDate(share.expire ? new Date(share.expire) : null)
  }, [share.expire])
  const { t, i18n } = useTranslation()

  const dateFormatterOptions: Intl.DateTimeFormatOptions = {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
  }
  const dateFormatter = new Intl.DateTimeFormat(
    i18n.language,
    dateFormatterOptions
  )
  const oldExpireDate = share.expire
    ? dateFormatter.format(
        new Date(share.expire.slice(0, 19).replace(' ', 'T'))
      )
    : ''

  const [date, setDate] = useState<Date | null>(
    share.expire ? new Date(share.expire) : null
  )

  const [setExpire, { loading }] = useMutation(SET_EXPIRE_MUTATION, {
    refetchQueries: [{ query, variables: { id } }],
  })

  const submit = () => {
    if (!date && enabled) return
    const formatDate = date
      ? dayjs(date).endOf('day').format('YYYY-MM-DDTHH:mm:ss') + 'Z'
      : null
    //Save the local time while treating it as UTC.
    setExpire({
      variables: {
        token: share.token,
        expire: formatDate,
      },
    })
  }

  return (
    <div className="px-4 py-3">
      <Checkbox
        label={t('sidebar.sharing.expiration_date', 'Expiration date')}
        checked={enabled}
        onChange={() => {
          const next = !enabled
          setEnabled(next)

          if (!next) {
            // If the checkbox is unchecked,set the expiration time to null.
            setDate(null)
            setExpire({
              variables: {
                token: share.token,
                expire: null,
              },
            })
          }
        }}
      />

      {enabled && (
        <div className="mt-2 w-full">
          <DatePicker
            selected={date}
            onChange={setDate}
            minDate={new Date()}
            placeholderText={oldExpireDate}
            value={oldExpireDate}
            customInput={
              <TextField fullWidth action={submit} loading={loading} />
            }
          />
        </div>
      )}
    </div>
  )
}

type MorePopoverProps = {
  id: string
  query: DocumentNode
  share: sidebarGetAlbumShares_album_shares
}

const MorePopover = ({ id, share, query }: MorePopoverProps) => {
  const { t } = useTranslation()

  return (
    <Popover className="relative">
      <Popover.Button
        className={settingsButtonClass('subtle', 'sm', 'h-8 w-8 p-0')}
        title={t('sidebar.sharing.more', 'More')}
      >
        <MoreIcon className="h-4 w-4" />
      </Popover.Button>

      <Popover.Panel>
        <ArrowPopoverPanel width={260}>
          <MorePopoverSectionLabel id={id} share={share} query={query} />
          <MorePopoverSectionPassword id={id} share={share} query={query} />
          <MorePopoverSectionExpiration id={id} share={share} query={query} />
        </ArrowPopoverPanel>
      </Popover.Panel>
    </Popover>
  )
}

type SidebarShareAlbumProps = {
  id: string
}

export const SidebarAlbumShare = ({ id }: SidebarShareAlbumProps) => {
  const { t } = useTranslation()

  const {
    loading: queryLoading,
    error: sharesError,
    data: sharesData,
  } = useQuery<sidebarGetAlbumShares, sidebarGetAlbumSharesVariables>(
    SHARE_ALBUM_QUERY,
    { variables: { id } }
  )

  const [shareAlbum, { loading: mutationLoading }] = useMutation<
    sidebarAlbumAddShare,
    sidebarAlbumAddShareVariables
  >(ADD_ALBUM_SHARE_MUTATION, {
    refetchQueries: [{ query: SHARE_ALBUM_QUERY, variables: { id } }],
  })

  const loading = queryLoading || mutationLoading

  if (sharesError) {
    return <div>Error: {sharesError.message}</div>
  }

  if (loading) {
    return <div>{t('general.loading.shares', 'Loading shares...')}</div>
  }

  return (
    <SidebarShare
      id={id}
      isPhoto={false}
      loading={loading}
      shares={sharesData?.album.shares}
      shareItem={shareAlbum}
    />
  )
}
type SidebarSharePhotoProps = {
  id: string
}

export const SidebarPhotoShare = ({ id }: SidebarSharePhotoProps) => {
  const { t } = useTranslation()

  const [
    loadShares,
    { loading: queryLoading, error: sharesError, data: sharesData },
  ] = useLazyQuery<sidebarGetPhotoShares, sidebarGetPhotoSharesVariables>(
    SHARE_PHOTO_QUERY
  )

  const [sharePhoto, { loading: mutationLoading }] = useMutation<
    sidebarPhotoAddShare,
    sidebarPhotoAddShareVariables
  >(ADD_MEDIA_SHARE_MUTATION, {
    refetchQueries: [{ query: SHARE_PHOTO_QUERY, variables: { id } }],
  })

  useEffect(() => {
    if (authToken()) {
      loadShares({
        variables: {
          id,
        },
      })
    }
  }, [id])

  const loading = queryLoading || mutationLoading

  if (sharesError) {
    return <div>Error: {sharesError.message}</div>
  }

  if (loading) {
    return <div>{t('general.loading.shares', 'Loading shares...')}</div>
  }

  return (
    <SidebarShare
      id={id}
      isPhoto={true}
      loading={loading}
      shares={sharesData?.media.shares}
      shareItem={sharePhoto}
    />
  )
}

type SidebarShareProps = {
  id: string
  isPhoto: boolean
  loading: boolean
  shares?: sidebarGetPhotoShares_media_shares[]
  shareItem: (item: { variables: { id: string } }) => Promise<unknown>
}

const SidebarShare = ({
  loading,
  shares,
  isPhoto,
  id,
  shareItem,
}: SidebarShareProps) => {
  const { t } = useTranslation()

  const query = isPhoto ? SHARE_PHOTO_QUERY : SHARE_ALBUM_QUERY

  const [deleteShare] = useMutation<
    sidebareDeleteShare,
    sidebareDeleteShareVariables
  >(DELETE_SHARE_MUTATION, {
    refetchQueries: [{ query: query, variables: { id } }],
  })

  if (shares === undefined) {
    return null
  }

  const optionsRows = shares.map(share => (
    <tr
      key={share.token}
      className="border-b border-gray-100 last:border-0 dark:border-dark-border"
    >
      <td className="py-3 pl-5 pr-2 w-full">
        <span className="mb-1 flex items-center gap-2 text-gray-700 dark:text-gray-300">
          <LinkIcon className="h-3.5 w-3.5 flex-shrink-0 text-gray-500 dark:text-gray-400" />
          <span className="text-xs font-semibold">
            {share.label || (
              <span className="uppercase">
                {t('sidebar.sharing.public_link', 'Public Link') + ' '}
              </span>
            )}
          </span>
        </span>
        <span className="block break-all pl-[22px] text-xs text-gray-500 dark:text-gray-400">
          {share.token}
        </span>
      </td>
      <td className="whitespace-nowrap py-3 pl-1 pr-4">
        <div className="flex items-center justify-end gap-1">
          <SettingsIconButton
            title={t('sidebar.sharing.copy_link', 'Copy Link')}
            aria-label={t('sidebar.sharing.copy_link', 'Copy Link')}
            onClick={() => {
              copy(`${location.origin}/share/${share.token}`)
            }}
          >
            <CopyIcon className="h-4 w-4" />
          </SettingsIconButton>
          <SettingsIconButton
            danger
            onClick={() => {
              deleteShare({ variables: { token: share.token } })
            }}
            title={t('sidebar.sharing.delete', 'Delete')}
            aria-label={t('sidebar.sharing.delete', 'Delete')}
          >
            <DeleteIcon className="h-4 w-4" />
          </SettingsIconButton>
          <MorePopover share={share} id={id} query={query} />

          {/* <ShareItemMoreDropdown share={share} id={id} isPhoto={isPhoto} /> */}
        </div>
      </td>
    </tr>
  ))

  if (optionsRows.length == 0) {
    optionsRows.push(
      <tr key="no-shares">
        <td
          colSpan={2}
          className="px-5 py-4 italic text-sm text-gray-500 dark:text-gray-400"
        >
          {t('sidebar.sharing.no_shares_found', 'No shares found')}
        </td>
      </tr>
    )
  }

  return (
    <SidebarSection
      id={isPhoto ? 'sidebar-media-sharing' : 'sidebar-album-sharing'}
      title={t('sidebar.sharing.title', 'Sharing options')}
      icon="sharing"
      tone="violet"
      flush
      footer={
        <SettingsButton
          variant="primary"
          size="sm"
          disabled={loading}
          onClick={() => {
            shareItem({
              variables: {
                id,
              },
            })
          }}
        >
          <AddIcon className="h-3.5 w-3.5" />
          <span>{t('sidebar.sharing.add_share', 'Add shares')}</span>
        </SettingsButton>
      }
    >
      <table className="w-full border-collapse">
        <tbody>{optionsRows}</tbody>
      </table>
    </SidebarSection>
  )
}
