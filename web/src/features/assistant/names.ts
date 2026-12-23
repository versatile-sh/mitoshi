import { skipToken } from '@reduxjs/toolkit/query'
import { useRunQuery } from '../../api/api'
import { useRoute } from '../../app/route'
import { runName } from '../../lib/runName'
import type { Names } from './context'

/** What the open page calls its run and its job, read from what the page has loaded. */
export const usePageNames = (): Names => {
  const route = useRoute()
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : skipToken
  const job = route.name === 'run' ? route.job : undefined
  return useRunQuery(key, {
    selectFromResult: ({ currentData }) => ({
      run: currentData ? runName(currentData.run) : undefined,
      job: currentData?.jobs?.find((j) => j.id === job)?.name,
    }),
  })
}
