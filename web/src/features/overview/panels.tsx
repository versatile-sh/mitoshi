import { useState } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { pct } from '../../lib/format'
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
  const { data, currentData, isLoading, isError, error, refetch } = useOverview()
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
      busy={currentData === undefined && data !== undefined && !isError}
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
  hint: string
  value: (t: Totals) => string
  bad?: (t: Totals) => boolean
}

const statDefs: Record<NowMetric, StatDef> = {
  failed_24h: {
    title: 'Failed, 24 h',
    hint: 'Runs that failed or timed out in the last day.',
    value: (t) => String(t.failed_24h),
    bad: (t) => t.failed_24h > 0,
  },
  success_rate_7d: {
    title: 'Success rate, 7 d',
    hint: 'Finished runs that passed in the last week.',
    value: (t) => pct(t.success_rate_7d),
  },
  open_prs: {
    title: 'Open pull requests',
    hint: 'Waiting for checks or review.',
    value: (t) => String(t.open_prs),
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
  const sub = failed ? 'Could not load the overview.' : def.hint
  return (
    <Stat
      id={`now-${metric}`}
      title={def.title}
      info={def.hint}
      value={value}
      tone={def.bad?.(t) ? 'danger' : 'neutral'}
      sub={first ? '' : sub}
      stale={isError && data !== undefined}
      menu={{ data: { title: def.title, value, detail: sub, totals: t } }}
    />
  )
}
