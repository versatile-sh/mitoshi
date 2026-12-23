import { useState } from 'react'
import { api, pendingPoll, poll, type RunKey } from '../../api/api'
import { isReading, READING_POLL_MS } from '../e2e/e2eApi'
import type { WindowArg } from '../performance/useWindow'
import { readFleetInterface, readPullInterface, readRunAccess, readRunInterface, readViewMap } from './read'
import type { FleetInterface, PullInterface, RunAccess, RunInterface, ViewMap } from './types'

type PullKey = { repo: string; number: number }
type ViewKey = RunKey & { view: string }

/** The paths of the lists that a CSV file can hold. */
export const paths = {
  controls: 'run/interface',
  problems: 'run/a11y',
  fleet: 'interface',
} as const

export const interfaceApi = api.injectEndpoints({
  endpoints: (b) => ({
    runInterface: b.query<RunInterface, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: paths.controls, params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readRunInterface(body),
      providesTags: ['Live'],
    }),
    viewMap: b.query<ViewMap, ViewKey>({
      query: ({ repo, id, attempt, view }) => ({
        path: 'run/interface/view',
        params: { repo, id, attempt, view },
      }),
      transformResponse: (body: unknown) => readViewMap(body),
      providesTags: ['Live'],
    }),
    runAccess: b.query<RunAccess, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: paths.problems, params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readRunAccess(body),
      providesTags: ['Live'],
    }),
    pullInterface: b.query<PullInterface, PullKey>({
      query: ({ repo, number }) => ({ path: 'pr/interface', params: { repo, number } }),
      transformResponse: (body: unknown) => readPullInterface(body),
      providesTags: ['Live'],
    }),
    fleetInterface: b.query<FleetInterface, WindowArg>({
      query: (scope) => ({ path: paths.fleet, params: scope }),
      transformResponse: (body: unknown) => readFleetInterface(body),
      providesTags: ['Live'],
    }),
  }),
})

const { useRunInterfaceQuery, useViewMapQuery, useRunAccessQuery, usePullInterfaceQuery } = interfaceApi

export const { useFleetInterfaceQuery } = interfaceApi

/** What a panel needs of an answer: the data, or whether the server still reads the files or could not. */
export type Asked<T> = {
  currentData?: T | undefined
  isError: boolean
  error?: unknown
  reading: boolean
  refetch: () => unknown
}

const useAgain = () => {
  const [waiting, setWaiting] = useState(false)
  return {
    options: waiting ? poll(READING_POLL_MS) : {},
    settle: <R extends { currentData?: unknown; error?: unknown }>(answer: R): R & { reading: boolean } => {
      const reading = isReading(answer)
      if (reading !== waiting) setWaiting(reading)
      return { ...answer, reading }
    },
  }
}

/** Which controls the tests of a run used, asked again by itself while the server reads the files of the run. */
export const useRunInterface = (run: RunKey, skip = false): Asked<RunInterface> => {
  const { options, settle } = useAgain()
  return settle(useRunInterfaceQuery(run, { ...options, skip }))
}

/** What stands where on one view of a run. */
export const useViewMap = (at: ViewKey): Asked<ViewMap> => {
  const { options, settle } = useAgain()
  return settle(useViewMapQuery(at, options))
}

/** The accessibility problems of a run. */
export const useRunAccess = (run: RunKey, skip = false): Asked<RunAccess> => {
  const { options, settle } = useAgain()
  return settle(useRunAccessQuery(run, { ...options, skip }))
}

/** What the runs of a pull request changed on the interface, asked again while some of them are being read; undefined until something is known, and null when it could not be read. */
export const usePullInterface = (pull: PullKey): PullInterface | null | undefined => {
  const [pending, setPending] = useState(0)
  const answer = usePullInterfaceQuery(pull, pendingPoll(pending))
  const left = answer.currentData ? answer.currentData.reading : Number(isReading(answer))
  if (left !== pending) setPending(left)
  return answer.currentData ?? (answer.isError ? null : undefined)
}
