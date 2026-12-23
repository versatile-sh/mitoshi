import { api } from '../../api/api'
import { useActiveOrg } from '../workspace/org'
import { readHistory, readProfile, type HistoryPoint, type TestProfile } from './types'

type ProfileArg = { repo: string; org: string; runs: number }
type HistoryArg = { repo: string; pkg: string; name: string; runs: number }

const profileApi = api.injectEndpoints({
  endpoints: (b) => ({
    testProfile: b.query<TestProfile, ProfileArg>({
      query: ({ repo, org, runs }) => ({ path: 'tests/profile', params: { repo, org, runs } }),
      transformResponse: (body: unknown) => readProfile(body),
      providesTags: ['Live'],
    }),
    testHistory: b.query<HistoryPoint[], HistoryArg>({
      query: ({ repo, pkg, name, runs }) => ({ path: 'tests/history', params: { repo, pkg, name, runs } }),
      transformResponse: (body: unknown) => readHistory(body),
    }),
  }),
})

export const { useTestProfileQuery, useTestHistoryQuery } = profileApi

/** The test profile of one repository, or of the active organization when `repo` is empty; it reads stored results, so it is cheap to refresh. */
export const useTestProfile = (repo: string, runs: number) => {
  const org = useActiveOrg()
  return useTestProfileQuery({ repo, org: repo ? '' : org, runs }, { refetchOnMountOrArgChange: 60 })
}
