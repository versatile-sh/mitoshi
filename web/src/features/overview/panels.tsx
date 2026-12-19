import type { ComponentType } from 'react'
import { useRunsQuery } from '../../api/api'
import { href } from '../../app/route'
import { matchesRepo, useVariables } from '../../app/variables'
import { duration, pct } from '../../lib/format'
import {
  Cell,
  ErrorState,
  RouteLink,
  SearchField,
  Segmented,
  Skeleton,
  Stat,
  Toolbar,
  useFirstLoad,
} from '../../ui'
import { GuidedEmpty, NoFollowedRepos, NoRuns, docsAction, routeAction } from '../onboarding/empty'
import { usePrsQuery } from '../prs/api'
import { selectPrs } from '../prs/derive'
import { PrCompactList } from '../prs/PrBits'
import { RunsTable } from '../runs/RunsTable'
import { TrendPanel } from '../runs/TrendPanel'
import { useState } from 'react'
import { useOverview } from './api'
import { useHalt } from '../fleet/useHalt'
import { filterRepos, healthCounts, totals, type HealthFilter, type Totals } from './derive'
import { RepoSummary } from '../repos/RepoSummary'
import type { PanelSpec, PanelType, RepoCardData, StatMetric } from './types'

export type PanelProps = { spec: PanelSpec }

const scoped = (repos: RepoCardData[], spec: PanelSpec): RepoCardData[] =>
  spec.repo ? repos.filter((r) => r.repo === spec.repo) : repos

const useFollowed = (): RepoCardData[] => {
  const { data } = useOverview()
  const vars = useVariables()
  return (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars))
}

const ReposPanel = () => {
  const { data, currentData, isLoading, isFetching, isError, error, refetch } = useOverview()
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
      busy={isFetching && currentData === undefined && data !== undefined}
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
            <RepoSummary key={r.repo} card={r} layout="card" />
          ))}
        </div>
      )}
    </Cell>
  )
}

type StatDef = {
  title: string
  hint: string
  value: (t: Totals) => string
  sub?: (t: Totals) => string
  bad?: (t: Totals) => boolean
}

const statDefs: Record<StatMetric, StatDef> = {
  running: {
    title: 'Running now',
    hint: 'Runs executing at this moment.',
    value: (t) => String(t.running),
    sub: (t) => `${t.queued} waiting for a runner`,
  },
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
  p50_duration: {
    title: 'Median duration',
    hint: 'Half of the runs finish faster than this.',
    value: (t) => duration(t.p50_duration_s),
  },
  open_prs: {
    title: 'Open pull requests',
    hint: 'Waiting for checks or review.',
    value: (t) => String(t.open_prs),
  },
}

const StatPanel = ({ spec }: PanelProps) => {
  const { data, isLoading, isError } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const failed = isError && data === undefined
  const followed = useFollowed()
  const def = statDefs[spec.metric ?? 'success_rate_7d']
  const t = totals(scoped(followed, spec))
  const value = first || failed ? '–' : def.value(t)
  const sub = failed ? 'Could not load the overview.' : (def.sub?.(t) ?? def.hint)
  return (
    <Stat
      id={`stat-${spec.id}`}
      title={spec.repo ? `${def.title} · ${spec.repo}` : def.title}
      info={def.hint}
      value={value}
      tone={def.bad?.(t) ? 'danger' : 'neutral'}
      sub={first ? '' : sub}
      stale={isError && data !== undefined}
      menu={{ data: { title: def.title, value, detail: sub, repo: spec.repo, totals: t } }}
    />
  )
}

const RepoPrs = ({ repo }: { repo: string }) => {
  const { data, isLoading, isError, error, refetch } = usePrsQuery({ repo })
  const first = useFirstLoad(isLoading, data !== undefined)
  const open = selectPrs(data ?? [], repo, 'open').slice(0, 6)
  return (
    <Cell
      id={`prs-${repo}`}
      body="list"
      stale={isError && data !== undefined}
      title="Open pull requests"
      meta={repo}
      actions={<RouteLink to={href({ name: 'repo', repo, tab: 'prs' })}>All</RouteLink>}
    >
      {first ? (
        <Skeleton lines={4} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : open.length === 0 ? (
        <GuidedEmpty
          title="No open pull requests"
          why="Nothing is waiting on checks or review."
          action={routeAction({ name: 'repo', repo, tab: 'prs' }, 'Open all pull requests')}
        />
      ) : (
        <PrCompactList prs={open} />
      )}
    </Cell>
  )
}

const PrsPanel = ({ spec }: PanelProps) => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const first = useFirstLoad(isLoading, data !== undefined)
  const followed = useFollowed()
  const { gap } = useHalt()
  if (spec.repo) return <RepoPrs repo={spec.repo} />
  const withPrs = followed.filter((r) => r.open_prs > 0)
  return (
    <Cell
      id={`prs-${spec.id}`}
      body="list"
      stale={isError && data !== undefined}
      title="Open pull requests"
      meta="all repositories"
    >
      {first ? (
        <Skeleton lines={4} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : withPrs.length === 0 ? (
        <GuidedEmpty
          title={gap?.title ?? 'No open pull requests'}
          why={gap?.why ?? 'Nothing is waiting on checks or review.'}
          action={routeAction({ name: 'repos' }, 'Open the repositories')}
        />
      ) : (
        <ul className="repo-pr-list">
          {withPrs.map((r) => (
            <li key={r.repo}>
              <RouteLink className="mono row-link" to={href({ name: 'repo', repo: r.repo, tab: 'prs' })}>
                {r.repo}
              </RouteLink>
              <span className="mono muted">{r.open_prs} open</span>
            </li>
          ))}
        </ul>
      )}
    </Cell>
  )
}

const useScopedRepo = (spec: PanelSpec): string => {
  const { data } = useOverview()
  return spec.repo ?? data?.repos[0]?.repo ?? ''
}

const RunsPanel = ({ spec }: PanelProps) => {
  const repo = useScopedRepo(spec)
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(isLoading, data !== undefined)
  return (
    <Cell
      id={`runs-${spec.id}`}
      body="list"
      stale={isError && data !== undefined}
      title="Recent runs"
      meta={repo}
      actions={
        repo ? <RouteLink to={href({ name: 'repo', repo, tab: 'runs' })}>All</RouteLink> : undefined
      }
    >
      {!repo || first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (data ?? []).length === 0 ? (
        <NoRuns repo={repo} />
      ) : (
        <RunsTable runs={(data ?? []).slice(0, 8)} />
      )}
    </Cell>
  )
}

const TrendBlock = ({ spec }: PanelProps) => {
  const repo = useScopedRepo(spec)
  const { data } = useRunsQuery({ repo }, { skip: !repo })
  return <TrendPanel repo={repo} runs={data ?? []} />
}

const PendingPanel = ({ spec }: PanelProps) => (
  <Cell id={`pending-${spec.id}`} title={spec.type}>
    <GuidedEmpty
      title="Not available in this build"
      why="This panel type is accepted in the configuration but this build does not render it."
      action={docsAction('CONFIG.md', 'Read the dashboard settings', '#dashboard-and-features')}
    />
  </Cell>
)

export const panelRegistry: Record<PanelType, ComponentType<PanelProps>> = {
  repos: ReposPanel,
  stat: StatPanel,
  prs: PrsPanel,
  runs: RunsPanel,
  trend: TrendBlock,
  findings: PendingPanel,
}
