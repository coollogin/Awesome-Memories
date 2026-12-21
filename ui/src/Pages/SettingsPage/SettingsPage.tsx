import React, { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import styled from 'styled-components'
import { useLocation } from 'react-router-dom'
import { useIsAdmin } from '../../components/routes/AuthorizedRoute'
import Layout from '../../components/layout/Layout'
import ScannerSection from './ScannerSection'
import AppearanceSection from './AppearanceSection'
import AccountSection from './AccountSection'
import StatsSection from './Stats/StatsSection'
import DatabaseBackupSection from './DatabaseBackup/DatabaseBackupSection'
import GroupsTable from './Groups/GroupsTable'
import AlbumAccessSection from './AlbumAccess/AlbumAccessSection'
import UsersTable from './Users/UsersTable'
import VersionInfo from './VersionInfo'
import SettingsSectionsDisclosure from './SettingsSectionNav'
import classNames from 'classnames'

type SectionTitleProps = {
  children: string
  nospace?: boolean
}

export const SectionTitle = ({ children, nospace }: SectionTitleProps) => {
  return (
    <h2
      className={classNames(
        'pb-1 border-b border-gray-200 dark:border-dark-border text-xl mb-5',
        !nospace && 'mt-6'
      )}
    >
      {children}
    </h2>
  )
}

export const InputLabelTitle = styled.h3.attrs({
  className: 'font-semibold mt-4',
})``

export const InputLabelDescription = styled.p.attrs({
  className: 'text-sm mb-2',
})``

const SettingsPage = () => {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()
  const location = useLocation()

  useEffect(() => {
    if (!location.hash) return
    const id = decodeURIComponent(location.hash.slice(1))
    const timer = window.setTimeout(() => {
      document
        .getElementById(id)
        ?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }, 100)
    return () => window.clearTimeout(timer)
  }, [location.hash, isAdmin])

  return (
    <Layout title={t('title.settings', 'Settings')}>
      <div className="mx-auto max-w-4xl pb-10">
        <header className="mb-5">
          <h1 className="text-2xl font-bold tracking-tight text-gray-900 dark:text-dark-text sm:text-3xl">
            {t('title.settings', 'Settings')}
          </h1>
          <p className="mt-1.5 max-w-2xl text-sm text-gray-600 dark:text-gray-300">
            {isAdmin
              ? t(
                  'settings.page.subtitle_admin',
                  'Appearance, library scanning, users, groups and album access.'
                )
              : t(
                  'settings.page.subtitle_user',
                  'Appearance and preferences of your account.'
                )}
          </p>
        </header>

        <SettingsSectionsDisclosure isAdmin={Boolean(isAdmin)} />

        <AppearanceSection />
        <AccountSection />
        {isAdmin && (
          <>
            <UsersTable />
            <GroupsTable />
            <AlbumAccessSection />
            <ScannerSection />
            <StatsSection />
            <DatabaseBackupSection />
          </>
        )}
        <VersionInfo />
      </div>
    </Layout>
  )
}

export default SettingsPage
