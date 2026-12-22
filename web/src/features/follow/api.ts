import { api, currentTransport } from '../../api/api'
import { endedSince, withFollow, withoutFollow } from './derive'
import { announce } from './notices'
import { readFollow, readFollows } from './read'
import type { Follow, Follows } from './types'

const demo = (): boolean => currentTransport().mode === 'demo'

const followApi = api.injectEndpoints({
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
      async onQueryStarted(f, { dispatch, queryFulfilled }) {
        const put = (one: Follow) =>
          dispatch(followApi.util.updateQueryData('follows', undefined, (all) => withFollow(all, one)))
        const shown = put(f)
        try {
          const { data } = await queryFulfilled
          if (data) put(data)
        } catch {
          shown.undo()
        }
      },
    }),
    unfollow: b.mutation<null, { repo: string; id: number }>({
      async queryFn({ repo, id }, _api, _extra, ask) {
        if (demo()) return { data: null }
        const answer = await ask({ path: 'follows', method: 'DELETE', params: { repo, id } })
        return answer.error ? { error: answer.error } : { data: null }
      },
      async onQueryStarted(run, { dispatch, queryFulfilled }) {
        const shown = dispatch(
          followApi.util.updateQueryData('follows', undefined, (all) => withoutFollow(all, run)),
        )
        await queryFulfilled.catch(() => shown.undo())
      },
    }),
  }),
})

export const { useFollowsQuery, useFollowMutation, useUnfollowMutation } = followApi
