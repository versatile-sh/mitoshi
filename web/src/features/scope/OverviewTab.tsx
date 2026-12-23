import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { duration, signedPct } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { capped, Cell, ClipLink, ErrorState, Icon, Skeleton, useFirstLoad } from '../../ui'
import { newestFirst } from '../fleet/derive'
import { useJobsPending } from '../fleet/useJobsPending'
import { NothingInRange } from '../onboarding/empty'
import { placeOf, TroubleRow } from '../overview/NeedsAttention'
import { RunLines } from '../runs/RunLines'
import { RUN_LIMIT, useRepoRuns } from '../trends/api'
import { bucketsFor, summarize } from '../trends/derive'
import { TrendTiles } from '../trends/TrendTiles'
import { useComparison } from '../trends/useComparison'
import { concernsOf, type Slower } from './attention'
import '../bounded.css'
import '../overview/overview.css'

const ROOM = { recent: 20, concerns: 12 }
const NARROW = { recent: 8, concerns: 5 }

const SlowerRow = ({ repo, slower }: { repo: string; slower: Slower }) => (
  <li>
    <Icon name="clock" size={16} className="scope-slower" />
    <span className="hm-what">
      <ClipLink
        className="hm-name row-link"
        tip={`Open the runs of ${slower.workflow}`}
        to={href({ name: 'repo', repo, tab: 'workflows', workflow: slower.workflow })}
      >
        {slower.workflow}
      </ClipLink>
      <span className="hm-where">Usually {duration(slower.medianS)}</span>
    </span>
    <span className="hm-state">
      <span className="scope-slower">{signedPct(slower.pct)} slower</span>
      <span>than before</span>
    </span>
  </li>
)

const Attention = ({ runs, repo, most }: { runs: RunSummary[]; repo: string; most: number }) => {
  const { rows } = useMemo(() => capped(concernsOf(runs), most), [runs, most])
  if (rows.length === 0)
    return (
      <NothingInRange
        title="Nothing needs attention"
        why="No run failed and no workflow got slower in this time range."
        beside
      />
    )
  return (
    <ul className="hm-list" aria-label="What needs attention">
      {rows.map((c) =>
        c.kind === 'slower' ? (
          <SlowerRow key={c.key} repo={repo} slower={c.slower} />
        ) : (
          <TroubleRow key={c.key} trouble={c.trouble} place={placeOf(c.trouble.run)} />
        ),
      )}
    </ul>
  )
}

/** The repository at a glance: its figures over the range, its latest runs and what needs a look; the lists scroll in their panels. */
export const OverviewTab = ({ repo }: { repo: string }) => {
  const time = useTimeRange()
  const { data, runs, isLoading, isError, error, refetch } = useRepoRuns(repo, false)
  const first = useFirstLoad(isLoading, data !== undefined)
  const jobsPending = useJobsPending(repo)
  const { mode } = useConfig()
  const now = useNow(60_000)
  const most = useMedia('(min-width: 64rem)') ? ROOM : NARROW
  const frame = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', now, runs.length >= RUN_LIMIT),
    [runs, time, mode, now],
  )
  const comparison = useComparison(repo, runs, frame.sizeMs, true)
  const s = useMemo(() => summarize(runs), [runs])
  const { rows: recent, hidden } = useMemo(() => capped(newestFirst(runs), most.recent), [runs, most])
  const stale = isError && data !== undefined

  if (isError && data === undefined)
    return (
      <Cell id="repo-overview-error" title="Overview" size="fill">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  return (
    <div className="fill-host">
      <TrendTiles
        scope="repo"
        runs={runs}
        summary={s}
        frame={frame}
        loading={first}
        jobsPending={jobsPending}
        stale={isError}
        previous={comparison.state === 'ready' ? comparison.summary : null}
      />
      <div className="panel-frame scope-frame">
        <Cell
          id="repo-recent"
          body="list"
          size="fill"
          stale={stale}
          title="Recent runs"
          info="The newest runs of this repository in the selected range."
          meta={first ? undefined : hidden > 0 ? `${recent.length} of ${runs.length}` : `${runs.length}`}
          seeAll={{ to: href({ name: 'repo', repo, tab: 'runs' }), label: 'All runs' }}
          data={recent}
        >
          {first ? (
            <Skeleton lines={8} />
          ) : recent.length === 0 ? (
            <NothingInRange
              title="No runs in this range"
              why="Runs appear here as soon as a workflow starts inside the selected time range."
            />
          ) : (
            <RunLines runs={recent} label="Recent runs" />
          )}
        </Cell>
        <Cell
          id="repo-attention"
          body="list"
          size="fill"
          stale={stale}
          title="Needs attention"
          info="One row for each workflow and branch that still fails, then the workflows whose newer runs take longer than the older ones, then what failed and has passed since."
          seeAll={{ to: href({ name: 'repo', repo, tab: 'failures' }), label: 'All failures' }}
          data={concernsOf(runs)}
        >
          {first ? <Skeleton lines={6} /> : <Attention runs={runs} repo={repo} most={most.concerns} />}
        </Cell>
      </div>
    </div>
  )
}
