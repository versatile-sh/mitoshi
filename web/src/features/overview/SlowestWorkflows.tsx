import { useContext, useMemo } from 'react'
import { href } from '../../app/route'
import { RankBars, type RankRow } from '../../lib/chart'
import { plural } from '../../lib/format'
import { shortRepo } from '../../lib/repo'
import { Cell, OrgScope } from '../../ui'
import { slowestWorkflows } from '../fleet/derive'
import { NothingInRange } from '../onboarding/empty'
import { Held } from './Held'
import type { FleetView } from './useFleetView'

const LIMIT = 15

/** The workflows that usually take longest, each with its bar and a link to its runs. */
export const SlowestWorkflows = ({ fleet }: { fleet: FleetView }) => {
  const org = useContext(OrgScope)
  const slow = useMemo(() => slowestWorkflows(fleet.runs, LIMIT), [fleet.runs])
  const rows = slow.map((w): RankRow => ({
    id: `${w.repo}/${w.workflow}`,
    label: `${shortRepo(w.repo, org)} · ${w.workflow}`,
    value: w.p50_s,
    note: plural(w.runs, 'run'),
    color: 'var(--viz-1)',
    to: href({ name: 'repo', repo: w.repo, tab: 'workflows', workflow: w.workflow }),
  }))
  return (
    <Cell
      id="slowest-workflows"
      body="chart"
      size="fill"
      stale={fleet.stale}
      title="Slowest workflows"
      info="The workflows that usually take longest, by their runs in the selected range that passed or failed. A name opens the runs of its workflow."
      seeAll={{ to: href({ name: 'runs' }), label: 'All runs' }}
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
            title="No run passed or failed in this range"
            why="Workflows are ranked here by the runs that did. Cancelled ones stop early and do not count."
          />
        ) : (
          <RankBars label="Workflows by usual duration" kind="seconds" rows={rows} />
        )}
      </Held>
    </Cell>
  )
}
