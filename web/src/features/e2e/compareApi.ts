import { useState } from 'react'
import { poll, type RunKey } from '../../api/api'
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

const useWaiting = () => {
  const [waiting, setWaiting] = useState(false)
  return {
    options: waiting ? poll(READING_POLL_MS) : {},
    wait: (more: boolean) => {
      if (more !== waiting) setWaiting(more)
    },
  }
}

/** What a run did to the browser tests against its base; the base is read for it, so `skip` leaves it unasked while nobody looks at it. */
export const useE2EComparison = (run: RunKey, skip: boolean) => {
  const { options, wait } = useWaiting()
  const answer = useE2eComparisonQuery(run, { ...options, skip })
  const reading = isReading(answer)
  wait(reading)
  return { ...answer, reading }
}

/** The browser tests of a pull request, asked again by itself while some of its runs are still being read; `reading` says that there is no answer at all yet. */
export const usePullTests = (pull: PullKey) => {
  const { options, wait } = useWaiting()
  const answer = usePullTestsQuery(pull, options)
  const { currentData } = answer
  const reading = isReading(answer)
  wait(currentData ? currentData.reading + currentData.looking > 0 : reading)
  return { ...answer, reading }
}
