import React, { createContext, useContext, useMemo } from 'react'
import { ApolloError, gql, useQuery } from '@apollo/client'

export const SCANNER_STATUS_QUERY = gql`
  query scannerStatusQuery {
    scannerStatus {
      active
      inProgress
      waiting
      completed
      total
      filePhase
      filesCompleted
      filesTotal
    }
  }
`

export type ScannerStatus = {
  active: boolean
  inProgress: number
  waiting: number
  completed: number
  total: number
  filePhase: string
  filesCompleted: number
  filesTotal: number
}

export type ScannerStatusQueryData = {
  scannerStatus: ScannerStatus
}

type ScannerStatusContextValue = {
  status?: ScannerStatus
  error?: ApolloError
  refetch: () => Promise<unknown>
}

const ScannerStatusContext = createContext<
  ScannerStatusContextValue | undefined
>(undefined)

export const ScannerStatusProvider = ({
  enabled,
  children,
}: {
  enabled: boolean
  children: React.ReactNode
}) => {
  const { data, error, refetch } = useQuery<ScannerStatusQueryData>(
    SCANNER_STATUS_QUERY,
    {
      skip: !enabled,
      pollInterval: 2000,
      fetchPolicy: 'network-only',
    }
  )

  const status = enabled ? data?.scannerStatus : undefined
  const statusError = enabled ? error : undefined

  const value = useMemo(
    () => ({
      status,
      error: statusError,
      refetch,
    }),
    [status, statusError, refetch]
  )

  return (
    <ScannerStatusContext.Provider value={value}>
      {children}
    </ScannerStatusContext.Provider>
  )
}

export const useScannerStatus = () => {
  const context = useContext(ScannerStatusContext)

  if (!context) {
    throw new Error(
      'useScannerStatus must be used within ScannerStatusProvider'
    )
  }

  return context
}
