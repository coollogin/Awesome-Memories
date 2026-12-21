import React from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { SettingsButton } from '../../Pages/SettingsPage/SettingsPanel'
import ActionIcon from '../../Pages/SettingsPage/SettingsIcons'

type BackButtonProps = {
  to: string
  className?: string
}

export const BackButton = ({ to, className }: BackButtonProps) => {
  const { t } = useTranslation()
  const navigate = useNavigate()

  return (
    <SettingsButton
      variant="ghost"
      className={className}
      onClick={() => navigate(to)}
    >
      <ActionIcon name="arrow-left" />
      {t('general.back', 'Back')}
    </SettingsButton>
  )
}

export default BackButton
