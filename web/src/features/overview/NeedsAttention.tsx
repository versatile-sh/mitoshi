import { useContext, useMemo } from 'react'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { dateTime, relativeShort } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { shortRepo } from '../../lib/repo'
import { runName, runWorkflowLine } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import { capped, Cell, ClipLink, OrgScope, StatusIcon } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { Age } from './Age'
import { needsAttention, type Trouble } from './attention'
import { Held } from './Held'
import { MoreLine } from './MoreLine'
import type { FleetView } from './useFleetView'

const MOST = { room: 25, narrow: 6 }

/** Where a run ran, without what its name already says. */
export const placeOf = (run: RunSummary, repo = ''): string =>
  [repo, runWorkflowLine(run) === null ? '' : run.workflow, run.branch].filter(Boolean).join(' · ')

const State = ({ trouble: { open, streak, since, run, updates } }: { trouble: Trouble }) => {
  const now = useNow(RELATIVE_TICK_MS)
  if (!open || updates || streak < 2)
    return (
      <span className="hm-state">
        <span className={open ? 'hm-state-now' : 'hm-state-past'}>
          {!open ? 'Passed since' : updates ? `${updates} updates failed` : 'Last run failed'}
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

/** One workflow and branch with a failed run: the run, where it ran and for how long it fails. */
export const TroubleRow = ({ trouble, place }: { trouble: Trouble; place: string }) => {
  const { run, open } = trouble
  return (
    <li className={open ? undefined : 'is-past'}>
      <StatusIcon status={run.status} conclusion={run.conclusion} />
      <span className="hm-what">
        <ClipLink className="hm-name row-link" tip={runName(run)} to={runLink(run)}>
          {runName(run)}
        </ClipLink>
        <ClipText className="hm-where" tip={placeOf(run, run.repo)} tabbable={false}>
          {place}
        </ClipText>
      </span>
      <State trouble={trouble} />
    </li>
  )
}

/** What to look at first: each workflow and branch that is still failing, then what failed and has passed since. */
export const NeedsAttention = ({ fleet }: { fleet: FleetView }) => {
  const { runs, held, first } = fleet
  const org = useContext(OrgScope)
  const most = useMedia('(min-width: 64rem)') ? MOST.room : MOST.narrow
  const all = useMemo(() => needsAttention(runs, held), [runs, held])
  const { rows, hidden } = useMemo(() => capped(all, most), [all, most])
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
      seeAll={{ to: href({ name: 'failures' }), label: 'All failures' }}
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
          <>
            <ul className="hm-list" aria-label="Runs that need attention">
              {rows.map((t) => (
                <TroubleRow key={t.key} trouble={t} place={placeOf(t.run, shortRepo(t.run.repo, org))} />
              ))}
            </ul>
            <MoreLine hidden={hidden} to={href({ name: 'failures' })} />
          </>
        )}
      </Held>
    </Cell>
  )
}
