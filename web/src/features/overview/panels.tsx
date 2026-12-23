import { useState } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { pct } from '../../lib/format'
import { outOf } from '../../lib/rates'
import { Cell, ErrorState, SearchField, Segmented, Skeleton, Stat, Toolbar, useFirstLoad } from '../../ui'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { RepoSummary } from '../repos/RepoSummary'
import { useOverview } from './api'
import { filterRepos, healthCounts, totals, type HealthFilter, type Totals } from './derive'
import type { RepoCardData, StatMetric } from './types'

const useFollowed = (): RepoCardData[] => {
  const { data } = useOverview()
  const vars = useVariables()
  return (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars))
}

/** The followed repositories as cards, to search and to narrow by health. */
export const ReposPanel = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const [health, setHealth] = useState<HealthFilter>('all')
  const [search, setSearch] = useState('')
  const all = useFollowed()
  const counts = healthCounts(all)
  const repos = filterRepos(all, health, search)
  return (
    <Cell
      id="repos"
      body="list"
      stale={isError && data !== undefined}
      title="Repositories"
      info="Every followed repository with its health, recent runs and open pull requests."
      data={repos}
      meta={data ? `${repos.length} of ${all.length}` : undefined}
      actions={
        <Toolbar>
          <SearchField
            label="Search repositories"
            placeholder="owner/name"
            value={search}
            onChange={setSearch}
          />
          <Segmented
            label="Health"
            value={health}
            options={[
              { value: 'all', label: `All ${counts.all}` },
              { value: 'failing', label: `Failing ${counts.failing}` },
              { value: 'warn', label: `Attention ${counts.warn}` },
              { value: 'ok', label: `Healthy ${counts.ok}` },
            ]}
            onChange={setHealth}
          />
        </Toolbar>
      }
    >
      {first ? (
        <Skeleton lines={6} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : repos.length === 0 ? (
        all.length ? (
          <GuidedEmpty
            title="No repository matches the filters"
            why="No followed repository fits this search and health filter."
            action={{
              kind: 'button',
              label: 'Clear the filters',
              onClick: () => {
                setSearch('')
                setHealth('all')
              },
            }}
          />
        ) : (
          <NoFollowedRepos />
        )
      ) : (
        <div className="repo-grid fill-grid">
          {repos.map((r) => (
            <RepoSummary key={r.repo} card={r} />
          ))}
        </div>
      )}
    </Cell>
  )
}

export type NowMetric = Exclude<StatMetric, 'running' | 'p50_duration'>

type StatDef = {
  title: string
  info: string
  value: (t: Totals) => string
  sub: (t: Totals) => string
  bad?: (t: Totals) => boolean
}

const statDefs: Record<NowMetric, StatDef> = {
  failed_24h: {
    title: 'Failed, 24 h',
    info: 'Runs that failed or timed out in the last day. Of a repository with runs on its default branch only those count.',
    value: (t) => String(t.failed_24h),
    sub: () => 'On the default branches',
    bad: (t) => t.failed_24h > 0,
  },
  success_rate_7d: {
    title: 'Success rate, 7 d',
    info: 'Runs that passed in the last seven days, out of those that passed or failed. Cancelled and skipped runs do not count. Of a repository with runs on its default branch only those count.',
    value: (t) => pct(t.week.passedPct, 1),
    sub: (t) => outOf(t.week.passed, t.week),
  },
  open_prs: {
    title: 'Open pull requests',
    info: 'Pull requests that are open now in the followed repositories.',
    value: (t) => String(t.open_prs),
    sub: () => 'Waiting for checks or review',
  },
}

/** One figure of the followed repositories as they are now, whatever the time range. */
export const NowStat = ({ metric }: { metric: NowMetric }) => {
  const { data, isLoading, isError } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const failed = isError && data === undefined
  const def = statDefs[metric]
  const t = totals(useFollowed())
  const value = first || failed ? '–' : def.value(t)
  const sub = failed ? 'Could not load the overview.' : def.sub(t)
  return (
    <Stat
      id={`now-${metric}`}
      title={def.title}
      info={def.info}
      value={value}
      tone={def.bad?.(t) ? 'danger' : 'neutral'}
      sub={first ? '' : sub}
      stale={isError && data !== undefined}
      menu={{ data: { title: def.title, value, detail: sub, totals: t } }}
    />
  )
}
