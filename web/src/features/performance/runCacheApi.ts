import { api } from '../../api/api'
import { readRunCaches, type RunCaches } from './cacheUses'

export type RunCacheArg = { repo: string; id: number; attempt?: number | undefined }

export const runCacheApi = api.injectEndpoints({
  endpoints: (b) => ({
    runCache: b.query<RunCaches, RunCacheArg>({
      query: ({ repo, id, attempt }) => ({ path: 'run/cache', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readRunCaches(body),
    }),
  }),
})

/** What each job and step of a run did with its caches; ask again with `pendingPoll(data.pending)` while logs are still being read. */
export const { useRunCacheQuery } = runCacheApi
