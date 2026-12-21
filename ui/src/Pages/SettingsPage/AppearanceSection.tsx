import React from 'react'
import { useTranslation } from 'react-i18next'
import SettingsPanel, { SettingsPanelCheckNote } from './SettingsPanel'
import UserPreferences from './UserPreferences'
import { SettingsSectionIcon } from '../../components/layout/settingsNavigation'

const AppearanceSection = () => {
  const { t } = useTranslation()

  return (
    <SettingsPanel
      id="appearance"
      tone="violet"
      icon={<SettingsSectionIcon name="appearance" className="h-5 w-5" />}
      title={t('settings.sections.appearance', 'Appearance')}
      description={t(
        'settings.appearance.description',
        'Theme and interface language for your account.'
      )}
      footer={
        <SettingsPanelCheckNote>
          {t('settings.appearance.autosave', 'Changes are saved automatically')}
        </SettingsPanelCheckNote>
      }
    >
      <UserPreferences />
    </SettingsPanel>
  )
}

export default AppearanceSection
