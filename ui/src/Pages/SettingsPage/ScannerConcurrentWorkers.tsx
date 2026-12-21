import React, { useRef, useState } from 'react'
import { useQuery, useMutation, gql } from '@apollo/client'
import { useTranslation } from 'react-i18next'
import { concurrentWorkersQuery } from './__generated__/concurrentWorkersQuery'
import {
  setConcurrentWorkers,
  setConcurrentWorkersVariables,
} from './__generated__/setConcurrentWorkers'
import { TextField } from '../../primitives/form/Input'

export const CONCURRENT_WORKERS_QUERY = gql`
  query concurrentWorkersQuery {
    siteInfo {
      concurrentWorkers
    }
  }
`

export const SET_CONCURRENT_WORKERS_MUTATION = gql`
  mutation setConcurrentWorkers($workers: Int!) {
    setScannerConcurrentWorkers(workers: $workers)
  }
`

const MIN_WORKERS = 1
const MAX_WORKERS = 24

export const ScannerConcurrentWorkers = () => {
  const { t } = useTranslation()

  const workerAmountServerValue = useRef<null | number>(null)
  const [workerAmount, setWorkerAmount] = useState(0)

  const workerAmountQuery = useQuery<concurrentWorkersQuery>(
    CONCURRENT_WORKERS_QUERY,
    {
      onCompleted(data) {
        setWorkerAmount(data.siteInfo.concurrentWorkers)
        workerAmountServerValue.current = data.siteInfo.concurrentWorkers
      },
    }
  )

  const [setWorkersMutation, workersMutationData] = useMutation<
    setConcurrentWorkers,
    setConcurrentWorkersVariables
  >(SET_CONCURRENT_WORKERS_MUTATION)

  const updateWorkerAmount = (workerAmount: number) => {
    if (workerAmountServerValue.current != workerAmount) {
      workerAmountServerValue.current = workerAmount
      setWorkersMutation({
        variables: {
          workers: workerAmount,
        },
      })
    }
  }

  const stepWorkers = (delta: number) => {
    const next = Math.min(
      MAX_WORKERS,
      Math.max(MIN_WORKERS, (workerAmount || MIN_WORKERS) + delta)
    )
    setWorkerAmount(next)
    updateWorkerAmount(next)
  }

  return (
    <div className="flex flex-wrap items-center justify-between gap-4 border-t border-gray-100 py-4 dark:border-dark-border">
      <div className="min-w-0">
        <label
          htmlFor="scanner_concurrent_workers_field"
          className="block text-sm font-semibold text-gray-800 dark:text-dark-text"
        >
          {t('settings.concurrent_workers.title', 'Scanner concurrent workers')}
        </label>
        <p className="mt-0.5 max-w-md text-xs leading-relaxed text-gray-500 dark:text-gray-400">
          {t(
            'settings.concurrent_workers.description',
            'The maximum amount of scanner jobs that is allowed to run at once'
          )}
        </p>
      </div>
      <div className="flex flex-shrink-0 items-center gap-1.5">
        <button
          type="button"
          aria-label={t(
            'settings.concurrent_workers.decrease',
            'Decrease concurrent workers'
          )}
          disabled={
            workerAmountQuery.loading ||
            workersMutationData.loading ||
            workerAmount <= MIN_WORKERS
          }
          onClick={() => stepWorkers(-1)}
          className="flex h-9 w-9 items-center justify-center rounded-lg border border-gray-200 bg-white text-base font-semibold text-gray-600 outline-none transition-colors hover:bg-gray-50 focus-visible:ring-2 focus-visible:ring-blue-400 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-border dark:bg-dark-bg2 dark:text-gray-300 dark:hover:bg-dark-bg"
        >
          −
        </button>
        <TextField
          disabled={workerAmountQuery.loading || workersMutationData.loading}
          type="number"
          min="1"
          max="24"
          id="scanner_concurrent_workers_field"
          value={workerAmount}
          onChange={event => {
            setWorkerAmount(parseInt(event.target.value))
          }}
          onBlur={() => updateWorkerAmount(workerAmount)}
          onKeyDown={event =>
            event.key == 'Enter' && updateWorkerAmount(workerAmount)
          }
          className="w-20 text-center"
        />
        <button
          type="button"
          aria-label={t(
            'settings.concurrent_workers.increase',
            'Increase concurrent workers'
          )}
          disabled={
            workerAmountQuery.loading ||
            workersMutationData.loading ||
            workerAmount >= MAX_WORKERS
          }
          onClick={() => stepWorkers(1)}
          className="flex h-9 w-9 items-center justify-center rounded-lg border border-gray-200 bg-white text-base font-semibold text-gray-600 outline-none transition-colors hover:bg-gray-50 focus-visible:ring-2 focus-visible:ring-blue-400 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-border dark:bg-dark-bg2 dark:text-gray-300 dark:hover:bg-dark-bg"
        >
          +
        </button>
      </div>
    </div>
  )
}
