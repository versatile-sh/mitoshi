import { useState } from 'react'
import { pendingPoll, poll, type RunKey } from '../../api/api'
import { isOutdated } from './compareDerive'
import { readComparison, readPullTests } from './compareRead'
import type { PullTests, RunComparison } from './compareTypes'
import { e2eApi, isReading, READING_POLL_MS } from './e2eApi'

type PullKey = { repo: string; number: number }

export const compareApi = e2eApi.injectEndpoints({
  endpoints: (b) => ({
    e2eComparison: b.query<RunComparison, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/e2e/compare', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readComparison(body),
      providesTags: ['Live'],
      onQueryStarted: async (run, store) => {
        const answer = await store.queryFulfilled.catch(() => null)
        const report = e2eApi.endpoints.e2eReport.select(run)(store.getState()).data
        if (answer && isOutdated(report, answer.data))
          void store.dispatch(
            e2eApi.endpoints.e2eReport.initiate(run, { forceRefetch: true, subscribe: false }),
          )
      },
    }),
    pullTests: b.query<PullTests, PullKey>({
      query: ({ repo, number }) => ({ path: 'pr/e2e', params: { repo, number } }),
      transformResponse: (body: unknown) => readPullTests(body),
      providesTags: ['Live'],
    }),
  }),
})

const { useE2eComparisonQuery, usePullTestsQuery } = compareApi

/** What a run did to the browser tests against its base; the base is read for it, so `skip` leaves it unasked while nobody looks at it. */
export const useE2EComparison = (run: RunKey, skip: boolean) => {
  const [waiting, setWaiting] = useState(false)
  const answer = useE2eComparisonQuery(run, { ...(waiting ? poll(READING_POLL_MS) : {}), skip })
  const reading = isReading(answer)
  if (reading !== waiting) setWaiting(reading)
  return { ...answer, reading }
}

/** The browser tests of a pull request, asked again by itself while some of its runs are still being read; `reading` says that there is no answer at all yet. */
export const usePullTests = (pull: PullKey) => {
  const [pending, setPending] = useState(0)
  const answer = usePullTestsQuery(pull, pendingPoll(pending))
  const { currentData } = answer
  const reading = isReading(answer)
  const left = currentData ? currentData.reading + currentData.looking : Number(reading)
  if (left !== pending) setPending(left)
  return { ...answer, reading }
}
