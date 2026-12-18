import { api } from '../../api/api'
import { readGithubStatus, type GithubStatus } from './read'

const setupApi = api.injectEndpoints({
  endpoints: (b) => ({
    githubStatus: b.query<GithubStatus | null, void>({
      query: () => ({ path: 'setup' }),
      transformResponse: (body: unknown) => readGithubStatus(body),
    }),
  }),
})

export const { useGithubStatusQuery } = setupApi
