import React, { useEffect } from 'react'
import { Helmet } from 'react-helmet'
import Routes from './components/routes/Routes'
import Messages from './components/messages/Messages'
import { useTranslation } from 'react-i18next'
import { loadTranslations } from './localization'
import { useLocation } from 'react-router'
import { useIsAdmin } from './components/routes/AuthorizedRoute'
import { ScannerStatusProvider } from './components/scanner/ScannerStatus'
import ScannerLoader from './components/scanner/ScannerLoader'

const App = () => {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const isAdmin = useIsAdmin()

  loadTranslations()

  useEffect(() => {
    window.scrollTo(0, 0)
    if (document.activeElement != document.body)
      (document.activeElement as HTMLInputElement).blur()
  }, [pathname])

  return (
    <>
      <Helmet>
        <meta
          name="description"
          content={t(
            'meta.description',
            'Simple and User-friendly Photo Gallery for Personal Servers'
          )}
        />
      </Helmet>
      <ScannerStatusProvider enabled={Boolean(isAdmin)}>
        <Routes />
        <ScannerLoader />
      </ScannerStatusProvider>
      <Messages />
    </>
  )
}

export default App
