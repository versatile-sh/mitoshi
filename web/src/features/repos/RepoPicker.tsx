import { useMemo, useState } from 'react'
import { useAppSelector } from '../../app/hooks'
import { clearVariables, matchesRepo, useVariables } from '../../app/variables'
import { href, type PickTab } from '../../app/route'
import { duration, pct, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  Delta,
  ErrorState,
  Page,
  RepoName,
  RouteLink,
  SearchField,
  Skeleton,
  Table,
  Td,
  Th,
} from '../../ui'
import { navItem } from '../../shell/nav'
import { RepoMark } from '../fleet/RepoMark'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { filterRepos } from '../overview/derive'
import type { RepoCardData } from '../overview/types'
import { SparkBars } from './RepoSummary'
import { HealthDot } from './RepoHealth'
import './repos.css'

const focus = {
  insights: {
    metric: 'Findings · last run',
    hint: 'Open a repository to see which findings could save the most time.',
  },
  failures: {
    metric: 'Failed · 24h',
    hint: 'Choose a repository to diagnose failed runs and inspect their logs.',
  },
  logs: { metric: 'Runs in range', hint: 'Choose a repository to search its run logs.' },
  trends: {
    metric: 'Median · 7d',
    hint: 'Compare duration with the prior week, then open a repository for trends.',
  },
}

const Signal = ({ card, tab }: { card: RepoCardData; tab: PickTab }) => {
  switch (tab) {
    case 'insights': {
      const findings = card.last_run?.findings
      return findings ? (
        <Badge tone="warn">{findings}</Badge>
      ) : (
        <span className="muted">{findings === 0 ? 'None' : '–'}</span>
      )
    }
    case 'failures':
      return card.failed_24h ? (
        <Badge tone="danger">{card.failed_24h}</Badge>
      ) : (
        <span className="muted">0</span>
      )
    case 'logs':
      return <span>{card.runs ?? '–'}</span>
    default:
      return (
        <span className="rp-signal">
          {duration(card.p50_duration_s)}
          <Delta pct={card.p50_trend_pct} />
        </span>
      )
  }
}

/** Repository selection with the signal behind each analysis destination. */
export const RepoPicker = ({ tab }: { tab: PickTab }) => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const vars = useVariables()
  const remembered = useAppSelector((s) => s.ui.repo)
  const now = useNow(60_000)
  const [search, setSearch] = useState('')
  const item = navItem(tab)
  const label = item?.label ?? tab
  const scoped = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const rows = useMemo(() => filterRepos(scoped, 'all', search), [scoped, search])

  const body = () => {
    if (isLoading) return <Skeleton lines={6} />
    if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (scoped.length === 0)
      return (data?.repos.length ?? 0) === 0 ? (
        <NoFollowedRepos />
      ) : (
        <GuidedEmpty
          title="No repository matches the Repository variable"
          why="The Repository variable in the variables bar excludes every followed repository."
          action={{ kind: 'button', label: 'Clear the variables', onClick: clearVariables }}
        />
      )
    if (rows.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches"
          why="No followed repository fits this search."
          action={{ kind: 'button', label: 'Clear the search', onClick: () => setSearch('') }}
        />
      )
    return (
      <Table className="rp-table rp-picker" label={label} sticky stack>
        <thead>
          <tr>
            <Th className="col-main">Repository</Th>
            <Th tip="Last 20 runs, oldest first. Height shows duration and colour shows outcome.">
              Recent runs
            </Th>
            <Th num>{focus[tab].metric}</Th>
            <Th num>Pass · 7d</Th>
            <Th num>Last run</Th>
          </tr>
        </thead>
        <tbody>
          {rows.map((card) => (
            <tr key={card.repo}>
              <td className="col-main">
                <span className="dt-name rp-name">
                  <RepoMark repo={card.repo} size="sm" />
                  <HealthDot health={card.health} />
                  <RouteLink className="rp-repo row-link" to={href({ name: 'repo', repo: card.repo, tab })}>
                    <RepoName repo={card.repo} />
                  </RouteLink>
                  {card.repo === remembered ? <Badge tone="neutral">Last opened</Badge> : null}
                </span>
              </td>
              <Td label="Recent runs">
                {card.sparkline.length ? (
                  <span className="rp-activity">
                    <SparkBars
                      card={card}
                      label={`Last ${card.sparkline.length} runs, ${card.sparkline.filter((p) => p.conclusion === 'success').length} passed`}
                    />
                  </span>
                ) : (
                  <span className="muted">No history</span>
                )}
              </Td>
              <Td label={focus[tab].metric} className="col-num mono">
                <Signal tab={tab} card={card} />
              </Td>
              <Td label="Pass · 7d" className="col-num mono">
                {pct(card.success_rate_7d)}
              </Td>
              <Td label="Last run" className="col-num muted mono">
                {card.last_run ? relative(card.last_run.created_at, now) : 'No runs yet'}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
    )
  }

  return (
    <Page title={label} subtitle={focus[tab].hint} width="wide">
      <div className="page-body">
        <Cell
          id="repo-picker"
          size="flow"
          reason="A short repository list sizes to its rows instead of leaving a void"
          title="Choose a repository"
          info="Most recent activity first. Findings count the latest run only, so a repository with older insights can show none. A dash means the server did not report a value."
          meta={data ? `${rows.length} of ${scoped.length}` : undefined}
          actions={
            <SearchField
              label="Search repositories"
              placeholder="Search repositories"
              value={search}
              onChange={setSearch}
            />
          }
        >
          {body()}
        </Cell>
      </div>
    </Page>
  )
}
