import { api, currentTransport } from '../../api/api'
import { isRecord } from '../../lib/record'
import { toProblem } from '../../lib/problem'
import { endedSince, findFollow, withFollow, withoutFollow } from './derive'
import { announce, announceRefusal } from './notices'
import { readFollow, readFollows } from './read'
import type { Follow, Follows } from './types'

const demo = (): boolean => currentTransport().mode === 'demo'

const whyOf = (thrown: unknown): string => toProblem(isRecord(thrown) ? thrown['error'] : undefined).detail

export const followApi = api.injectEndpoints({
  endpoints: (b) => ({
    follows: b.query<Follows, void>({
      query: () => ({ path: 'follows' }),
      transformResponse: readFollows,
      providesTags: ['Follows'],
      async onQueryStarted(_, asked) {
        const before = asked.getCacheEntry().data
        const answer = await asked.queryFulfilled.catch(() => null)
        if (answer) announce(endedSince(before, answer.data))
      },
    }),
    follow: b.mutation<Follow | null, Follow>({
      async queryFn(f, _api, _extra, ask) {
        if (demo()) return { data: null }
        const body = { repo: f.repo, id: f.id, sinks: f.sinks }
        const answer = await ask({ path: 'follows', method: 'POST', body })
        return answer.error ? { error: answer.error } : { data: readFollow(answer.data) }
      },
      async onQueryStarted(f, { dispatch, queryFulfilled, ...now }) {
        const had = findFollow(followApi.endpoints.follows.select()(now.getState()).data, f)
        const put = (one: Follow) =>
          dispatch(followApi.util.updateQueryData('follows', undefined, (all) => withFollow(all, one)))
        const shown = put(f)
        try {
          const { data } = await queryFulfilled
          if (data) put(data)
        } catch (e) {
          shown.undo()
          announceRefusal(f, {
            what: had ? 'Nothing was changed' : 'Could not follow this run',
            why: whyOf(e),
          })
        }
      },
    }),
    unfollow: b.mutation<null, { repo: string; id: number }>({
      async queryFn({ repo, id }, _api, _extra, ask) {
        if (demo()) return { data: null }
        const answer = await ask({ path: 'follows', method: 'DELETE', params: { repo, id } })
        return answer.error ? { error: answer.error } : { data: null }
      },
      async onQueryStarted(run, { dispatch, queryFulfilled, ...now }) {
        const had = findFollow(followApi.endpoints.follows.select()(now.getState()).data, run)
        const shown = dispatch(
          followApi.util.updateQueryData('follows', undefined, (all) => withoutFollow(all, run)),
        )
        await queryFulfilled.catch((e: unknown) => {
          shown.undo()
          if (had) announceRefusal(had, { what: 'Still following this run', why: whyOf(e) })
        })
      },
    }),
  }),
})

export const { useFollowsQuery, useFollowMutation, useUnfollowMutation } = followApi
