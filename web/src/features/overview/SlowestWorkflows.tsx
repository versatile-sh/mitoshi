import { useContext, useMemo } from 'react'
import { href } from '../../app/route'
import { RankBars, type RankRow } from '../../lib/chart'
import { plural } from '../../lib/format'
import { shortRepo } from '../../lib/repo'
import { Cell, OrgScope, RouteLink } from '../../ui'
import { slowestWorkflows } from '../fleet/derive'
import { NothingInRange } from '../onboarding/empty'
import { Held } from './Held'
import type { FleetView } from './useFleetView'

const LIMIT = 15

/** The workflows with the longest median duration, each with its bar and a link to the trends of its repository. */
export const SlowestWorkflows = ({ fleet }: { fleet: FleetView }) => {
  const org = useContext(OrgScope)
  const slow = useMemo(() => slowestWorkflows(fleet.runs, LIMIT), [fleet.runs])
  const rows = slow.map((w): RankRow => ({
    id: `${w.repo}/${w.workflow}`,
    label: `${shortRepo(w.repo, org)} · ${w.workflow}`,
    value: w.p50_s,
    note: plural(w.runs, 'run'),
    color: 'var(--viz-1)',
    to: href({ name: 'repo', repo: w.repo, tab: 'trends' }),
  }))
  return (
    <Cell
      id="slowest-workflows"
      body="chart"
      size="fill"
      stale={fleet.stale}
      title="Slowest workflows"
      info="Workflows ranked by the median duration of their finished runs in the selected range. A row opens the trends of its repository."
      actions={<RouteLink to={href({ name: 'runs' })}>All runs</RouteLink>}
      data={slow.map((p) => ({
        repo: p.repo,
        workflow: p.workflow,
        runs: p.runs,
        p50_s: p.p50_s,
        max_s: p.max_s,
      }))}
    >
      <Held fleet={fleet}>
        {slow.length === 0 ? (
          <NothingInRange
            title="No finished runs in this range"
            why={`${plural(fleet.runs.length, 'run')} in this time range, none finished. Workflows are ranked once a run completes.`}
          />
        ) : (
          <RankBars label="Workflows by median duration" kind="seconds" rows={rows} />
        )}
      </Held>
    </Cell>
  )
}
