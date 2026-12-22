import { useContext, useMemo } from 'react'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { dateTime, relativeShort } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { shortRepo } from '../../lib/repo'
import { runName } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import { capped, Cell, ClipLink, OrgScope, RouteLink, StatusIcon } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { Age } from './Age'
import { needsAttention, type Trouble } from './attention'
import { Held } from './Held'
import type { FleetView } from './useFleetView'

const LIMIT = 25

const placeOf = (run: RunSummary, repo = run.repo): string =>
  [repo, run.workflow, run.branch].filter(Boolean).join(' · ')

const State = ({ trouble: { open, streak, since, run } }: { trouble: Trouble }) => {
  const now = useNow(RELATIVE_TICK_MS)
  if (!open || streak < 2)
    return (
      <span className="hm-state">
        <span className={open ? 'hm-state-now' : 'hm-state-past'}>
          {open ? 'Last run failed' : 'Passed since'}
        </span>
        <Age at={run.created_at} />
      </span>
    )
  return (
    <span className="hm-state">
      <span className="hm-state-now">{streak} failed in a row</span>
      <time dateTime={since}>
        <span aria-hidden="true">for {relativeShort(since, now)}</span>
        <span className="visually-hidden">since {dateTime(Date.parse(since))}</span>
      </time>
    </span>
  )
}

/** What to look at first: each workflow and branch that is still failing, then what failed and has passed since. */
export const NeedsAttention = ({ fleet }: { fleet: FleetView }) => {
  const { runs, held, first } = fleet
  const org = useContext(OrgScope)
  const all = useMemo(() => needsAttention(runs, held), [runs, held])
  const { rows } = useMemo(() => capped(all, LIMIT), [all])
  const failing = all.filter((t) => t.open).length
  return (
    <Cell
      id="home-attention"
      body="list"
      size="fill"
      stale={fleet.stale}
      title="Needs attention"
      info="One row for each workflow and branch with a failed or timed-out run in the range. What is still failing comes first, the default branch before the others, then what has passed since. A row opens the newest failed run."
      meta={first || all.length === 0 ? undefined : failing ? `${failing} still failing` : 'All passed since'}
      actions={<RouteLink to={href({ name: 'runs', status: 'failed' })}>All failures</RouteLink>}
      data={all.map(({ run, open, streak, since }) => ({
        repo: run.repo,
        workflow: run.workflow,
        branch: run.branch,
        id: run.id,
        title: runName(run),
        failing: open,
        in_a_row: streak,
        since,
      }))}
    >
      <Held fleet={fleet} lines={6}>
        {rows.length === 0 ? (
          <NothingInRange
            title="Nothing needs attention"
            why="No run failed or timed out in this time range. A failure lands here as it happens."
          />
        ) : (
          <ul className="hm-list" aria-label="Runs that need attention">
            {rows.map((t) => (
              <li key={t.key} className={t.open ? undefined : 'is-past'}>
                <StatusIcon status={t.run.status} conclusion={t.run.conclusion} />
                <span className="hm-what">
                  <ClipLink className="hm-name row-link" tip={runName(t.run)} to={runLink(t.run)}>
                    {runName(t.run)}
                  </ClipLink>
                  <ClipText className="hm-where" tip={placeOf(t.run)} tabbable={false}>
                    {placeOf(t.run, shortRepo(t.run.repo, org))}
                  </ClipText>
                </span>
                <State trouble={t} />
              </li>
            ))}
          </ul>
        )}
      </Held>
    </Cell>
  )
}
