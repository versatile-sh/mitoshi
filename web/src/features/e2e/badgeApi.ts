import { api, currentTransport } from '../../api/api'
import { badgePath, readBadges, type BadgePick, type OpenBadge } from './badgeText'

const badgeApi = api.injectEndpoints({
  endpoints: (b) => ({
    openBadges: b.query<OpenBadge[], void>({
      query: () => ({ path: 'config' }),
      transformResponse: (body: unknown) => readBadges(body),
    }),
  }),
})

export const { useOpenBadgesQuery } = badgeApi

/** The picture of a badge as it is now; the sample data has one for the default branch and one for any other. */
export const badgePicture = (repo: string, pick: BadgePick): string =>
  currentTransport().mode === 'demo'
    ? `/demo/badge${pick.branch ? '-branch' : ''}.svg`
    : badgePath(repo, pick)
