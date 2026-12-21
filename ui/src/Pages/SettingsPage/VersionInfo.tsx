import React from 'react'
import { useTranslation } from 'react-i18next'
import SettingsPanel from './SettingsPanel'
import { SettingsSectionIcon } from '../../components/layout/settingsNavigation'

const VERSION = import.meta.env.REACT_APP_BUILD_VERSION ?? 'undefined'
const BUILD_DATE = import.meta.env.REACT_APP_BUILD_DATE ?? 'undefined'
const REPOSITORY_URL = 'https://github.com/coollogin/Awesome-Memories'
const REPOSITORY_LABEL = 'Awesome Memories'

const VersionInfo = () => {
  const { t } = useTranslation()

  const tiles: { key: string; label: string; content: React.ReactNode }[] = [
    {
      key: 'version',
      label: t('settings.version_info.version_title', 'Release Version'),
      content: VERSION,
    },
    {
      key: 'build',
      label: t('settings.version_info.build_date_title', 'Build date'),
      content: BUILD_DATE,
    },
    {
      key: 'github',
      label: t('settings.version_info.github_title', 'GitHub'),
      content: (
        <a
          href={REPOSITORY_URL}
          target="_blank"
          rel="noreferrer"
          className="text-blue-600 underline-offset-2 hover:underline dark:text-blue-400"
        >
          {REPOSITORY_LABEL}
        </a>
      ),
    },
  ]

  return (
    <SettingsPanel
      id="about"
      tone="slate"
      icon={<SettingsSectionIcon name="about" className="h-5 w-5" />}
      title={t('settings.version_info.title', 'Awesome Memories Version')}
      description={t(
        'settings.version_info.description',
        'Version, build date and GitHub repository of the running application.'
      )}
    >
      <dl className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {tiles.map(tile => (
          <div
            key={tile.key}
            className="min-w-0 rounded-xl border border-gray-200 bg-gray-50 px-4 py-3 dark:border-dark-border dark:bg-dark-bg"
          >
            <dt className="text-[11px] font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
              {tile.label}
            </dt>
            <dd className="mt-1 truncate text-sm font-medium text-gray-900 dark:text-dark-text">
              {tile.content}
            </dd>
          </div>
        ))}
      </dl>
    </SettingsPanel>
  )
}

export default VersionInfo
