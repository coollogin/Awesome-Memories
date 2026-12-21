import React from 'react'
import { gql, useQuery } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import SettingsPanel, { SettingsButton } from './SettingsPanel'
import { SettingsSectionIcon } from '../../components/layout/settingsNavigation'
import { userAvatarGradient, userInitial } from '../../helpers/avatar'

type AccountUserQueryData = {
  myUser: {
    id: string
    username: string
    admin: boolean
  }
}

const ACCOUNT_USER_QUERY = gql`
  query accountUserQuery {
    myUser {
      id
      username
      admin
    }
  }
`

const AccountSection = () => {
  const { t } = useTranslation()
  const { data } = useQuery<AccountUserQueryData>(ACCOUNT_USER_QUERY)
  const user = data?.myUser
  const username = user?.username ?? ''

  return (
    <SettingsPanel
      id="account"
      tone="blue"
      icon={<SettingsSectionIcon name="account" className="h-5 w-5" />}
      title={t('settings.sections.account', 'Account')}
      description={t(
        'settings.account.description',
        'Your account and current session.'
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-center gap-3">
          <span
            className={`flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-full bg-gradient-to-br ${userAvatarGradient(
              username
            )} text-sm font-semibold uppercase text-white`}
            aria-hidden="true"
          >
            {userInitial(username)}
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="truncate text-sm font-bold text-gray-900 dark:text-dark-text">
                {username}
              </span>
              {user && (
                <span
                  className={
                    user.admin
                      ? 'rounded-full bg-blue-50 px-2 py-0.5 text-[11px] font-semibold text-blue-700 dark:bg-blue-500/15 dark:text-blue-300'
                      : 'rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-semibold text-gray-600 dark:bg-dark-bg dark:text-gray-300'
                  }
                >
                  {user.admin
                    ? t('settings.account.role_admin', 'Administrator')
                    : t('settings.account.role_user', 'User')}
                </span>
              )}
            </div>
            <p className="text-xs text-gray-500 dark:text-gray-400">
              {t('settings.account.session_note', 'Current session')}
            </p>
          </div>
        </div>
        <SettingsButton
          variant="ghost"
          size="sm"
          onClick={() => {
            location.href = '/logout'
          }}
        >
          {t('settings.logout', 'Log out')}
        </SettingsButton>
      </div>
    </SettingsPanel>
  )
}

export default AccountSection
