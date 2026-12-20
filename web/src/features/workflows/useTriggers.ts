import { skipToken } from '@reduxjs/toolkit/query'
import { useMemo } from 'react'
import type { RunSummary } from '../../model/types'
import { useRunWorkflowQuery } from '../run/workflowApi'
import { NO_TRIGGERS, parseTriggers, type Triggers } from './triggers'

/** The triggers read from the workflow file of the given run; nothing is requested without a run or when `read` is false. */
export const useTriggers = (run: RunSummary | null, read: boolean) => {
  const { data, isLoading, isError } = useRunWorkflowQuery(
    run && read ? { repo: run.repo, id: run.id, attempt: run.attempt } : skipToken,
  )
  const triggers: Triggers = useMemo(() => (data ? parseTriggers(data.text) : NO_TRIGGERS), [data])
  return { triggers, known: data !== undefined, loading: isLoading, failed: isError }
}
