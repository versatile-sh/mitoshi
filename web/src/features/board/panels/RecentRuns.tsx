import { useContext, useMemo } from 'react'
import { href, useScopeRepo } from '../../../app/route'
import { runLink } from '../../../app/runLink'
import { duration } from '../../../lib/format'
import { useMedia } from '../../../lib/media'
import { shortRepo } from '../../../lib/repo'
import { runName } from '../../../lib/runName'
import type { RunSummary } from '../../../model/types'
import { capped, Cell, ClipLink, OrgScope, StatusIcon } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { NothingInRange } from '../../onboarding/empty'
import { Age } from '../../overview/Age'
import { Held } from '../../overview/Held'
import { MoreLine } from '../../overview/MoreLine'
import { placeOf } from '../../overview/NeedsAttention'
import type { FleetView } from '../../overview/useFleetView'
import { useElapsed } from '../../runs/elapsed'
import { activeFirst } from '../../runs/filter'

const MOST = { room: 25, narrow: 6 }

const Row = ({ run }: { run: RunSummary }) => {
  const org = useContext(OrgScope)
  const elapsed = useElapsed(run)
  return (
    <li>
      <StatusIcon status={run.status} conclusion={run.conclusion} />
      <span className="hm-what">
        <ClipLink className="hm-name row-link" tip={runName(run)} to={runLink(run)}>
          {runName(run)}
        </ClipLink>
        <ClipText className="hm-where" tip={placeOf(run, run.repo)} tabbable={false}>
          {placeOf(run, shortRepo(run.repo, org))}
        </ClipText>
      </span>
      <span className="hm-state">
        <span>{run.status === 'queued' ? 'Queued' : duration(elapsed)}</span>
        <Age at={run.created_at} />
      </span>
    </li>
  )
}

/** The runs of the range one after another: the ones that are going, then the newest. */
export const RecentRuns = ({ fleet }: { fleet: FleetView }) => {
  const repo = useScopeRepo()
  const newest = useMemo(() => activeFirst(fleet.runs), [fleet.runs])
  const room = useMedia('(min-width: 64rem)')
  const { rows, hidden } = capped(newest, room ? MOST.room : MOST.narrow)
  const to = href(repo ? { name: 'repo', repo, tab: 'runs' } : { name: 'runs' })
  return (
    <Cell
      id="recent-runs"
      body="list"
      stale={fleet.stale}
      title="Recent runs"
      info="The runs of the time range: the ones that are going first, then the newest. A row opens its run."
      seeAll={{ to, label: 'All runs' }}
      data={newest}
    >
      <Held fleet={fleet}>
        {rows.length === 0 ? (
          <NothingInRange
            title="No runs in this range"
            why="Runs appear here as soon as a workflow starts inside the selected time range."
          />
        ) : (
          <>
            <ul className="hm-list" aria-label="Recent runs">
              {rows.map((run) => (
                <Row key={`${run.repo}#${run.id}`} run={run} />
              ))}
            </ul>
            <MoreLine hidden={hidden} to={to} />
          </>
        )}
      </Held>
    </Cell>
  )
}
