import { useMemo } from 'react'
import { href } from '../../app/route'
import { matchesRepo, useVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { Cell, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { NoFollowedRepos } from '../onboarding/empty'
import { WORST_FIRST } from '../repos/fleetRepos'
import { DEFAULT_REPO_SORT, sortRepos } from '../repos/sort'
import { useRepoList } from '../fleet/api'
import { useOverview } from './api'
import { HealthTable } from './HealthTable'
import { MoreLine } from './MoreLine'
import { fitRows, isShort, useRowRoom } from './rowRoom'
import type { RepoCardData } from './types'

const USUAL = 8

const inTrouble = (r: RepoCardData): boolean => r.health === 'failing' || r.health === 'warn'

/** The repositories as Home lists them: the ones in trouble in the order of the Repositories page, worst first, then the one that ran last. */
export const homeHealth = (repos: readonly RepoCardData[]): RepoCardData[] => [
  ...sortRepos(repos.filter(inTrouble), WORST_FIRST),
  ...sortRepos(
    repos.filter((r) => !inTrouble(r)),
    DEFAULT_REPO_SORT,
  ),
]

/** The repositories that need a look, worst first and as many as the panel has room for; the last line leads to the rest. A few repositories take the whole width over the charts. */
export const HealthByRepo = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const vars = useVariables()
  const all = useMemo(
    () => homeHealth((data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars))),
    [data, vars],
  )
  const followed = useRepoList().length
  const short = isShort(data ? all.length : followed)
  const [room, list] = useRowRoom(USUAL)
  const { rows, hidden } = fitRows(all, short ? all.length : room)
  const page = href({ name: 'repos' })
  return (
    <Cell
      id="home-health"
      body="list"
      size={short ? 'grow' : 'fill'}
      stale={isError && data !== undefined}
      title="Health by repository"
      info="The repositories that need a look: what is failing first, the longest red one at the top, then what needs attention, then the ones that ran last. Health is about the default branch; the figures count the runs of every branch in the range. As many as fit are shown; all of them are on the Repositories page."
      meta={data ? plural(all.length, 'repository', 'repositories') : undefined}
      seeAll={{ to: page, label: 'All repositories' }}
      data={all}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : all.length === 0 ? (
        <NoFollowedRepos />
      ) : (
        <div ref={list} className="hm-fit">
          <HealthTable repos={rows} window={data?.window} />
          <MoreLine hidden={hidden} to={page} />
        </div>
      )}
    </Cell>
  )
}
