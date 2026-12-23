import { api, currentTransport, type RunKey } from '../../api/api'
import { useReading } from '../e2e/e2eApi'
import { readReplay, readSource } from './read'
import type { Replay } from './types'

/** One recording: the run, the test and the file of one of its attempts. */
export type ReplayKey = RunKey & { test: string; media: string }

type Part = 'page' | 'frame' | 'source'

const query = ({ repo, id, attempt, test, media }: ReplayKey) => ({ repo, id, attempt, test, media })

const replayApi = api.injectEndpoints({
  endpoints: (b) => ({
    e2eReplay: b.query<Replay, ReplayKey>({
      query: (key) => ({ path: 'run/e2e/replay', params: query(key) }),
      transformResponse: (body: unknown) => readReplay(body),
    }),
    e2eReplaySource: b.query<string, ReplayKey & { n: number }>({
      query: ({ n, ...key }) => ({ path: 'run/e2e/replay/source', params: { ...query(key), n } }),
      transformResponse: (body: unknown) => readSource(body),
    }),
  }),
})

const { useE2eReplayQuery } = replayApi

export const { useE2eReplaySourceQuery } = replayApi

/** One recording, asked again by itself while the server is `reading` it from its artifact; `skip` leaves it unasked. */
export const useReplay = (key: ReplayKey, skip: boolean) => {
  const { options, settle } = useReading()
  return settle(useE2eReplayQuery(key, { ...options, skip }))
}

/** Where one page or picture of a recording is served. */
export const partUrl = (key: ReplayKey, part: Part, n: number): string =>
  currentTransport().url({ path: `run/e2e/replay/${part}` as const, params: { ...query(key), n } })
