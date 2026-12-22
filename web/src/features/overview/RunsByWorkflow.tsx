import { useContext, useMemo } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { shortRepo } from '../../lib/repo'
import { Cell, ClipLink, OrgScope, RouteLink, ShareStack, Table, Td, Th } from '../../ui'
import { splitByWorkflow, type WorkflowSplit } from '../shares/byWorkflow'
import { resultShares } from '../shares/results'
import { Held } from './Held'
import { MoreLine } from './MoreLine'
import { fitRows, isShort, useRowRoom } from './rowRoom'
import type { FleetView } from './useFleetView'

const USUAL = 8

const SplitRow = ({ split: { repo, workflow, runs, failed, ended } }: { split: WorkflowSplit }) => {
  const org = useContext(OrgScope)
  const name = `${shortRepo(repo, org)} · ${workflow}`
  return (
    <tr>
      <Td label="Workflow">
        <ClipLink
          className="hm-name hm-strong row-link"
          tip={name}
          to={href({ name: 'repo', repo, tab: 'workflows', workflow })}
        >
          {name}
        </ClipLink>
      </Td>
      <Td label="How its runs ended">
        <ShareStack data={ended} label={name} legend={false} inOrder />
      </Td>
      <Td label="Failed" className={`col-num mono ${failed > 0 ? 'is-bad' : 'muted'}`}>
        {failed > 0 ? (
          <RouteLink
            className="goes"
            to={href({ name: 'repo', repo, tab: 'failures' })}
            aria-label={`${plural(failed, 'failed run')} of ${name}`}
          >
            {failed}
          </RouteLink>
        ) : (
          failed
        )}
      </Td>
      <Td label="Runs" className="col-num mono">
        {runs}
      </Td>
    </tr>
  )
}

/** How the runs of the range ended, all of them and then workflow by workflow, the one with most failures first and as many as the panel has room for. */
export const RunsByWorkflow = ({ fleet }: { fleet: FleetView }) => {
  const { runs } = fleet
  const all = useMemo(() => splitByWorkflow(runs), [runs])
  const whole = useMemo(() => resultShares(runs), [runs])
  const short = !fleet.first && isShort(all.length)
  const [room, list] = useRowRoom(USUAL)
  const { rows, hidden } = fitRows(all, short ? all.length : room)
  const page = href({ name: 'runs' })
  return (
    <Cell
      id="home-workflows"
      body="list"
      size={short ? 'grow' : 'fill'}
      stale={fleet.stale}
      title="Runs by workflow"
      info="How the runs that started in the range ended: every run in the bar at the top, then each workflow, the one with most failures first. Failed includes timed-out runs. A name opens the runs of its workflow."
      meta={fleet.first ? undefined : plural(all.length, 'workflow')}
      seeAll={{ to: page, label: 'All runs' }}
      data={all.map(({ repo, workflow, runs: count, failed }) => ({ repo, workflow, runs: count, failed }))}
    >
      <Held fleet={fleet}>
        <div ref={list} className="hm-fit">
          <div className="hm-whole">
            <ShareStack data={whole} label="How the runs ended" inOrder />
          </div>
          <Table className="hm-table" label="Workflows by failed runs">
            <thead>
              <tr>
                <Th>Workflow</Th>
                <Th className="hm-w-split">How its runs ended</Th>
                <Th num className="hm-w-count">
                  Failed
                </Th>
                <Th num className="hm-w-count">
                  Runs
                </Th>
              </tr>
            </thead>
            <tbody>
              {rows.map((split) => (
                <SplitRow key={split.key} split={split} />
              ))}
            </tbody>
          </Table>
          <MoreLine hidden={hidden} to={page} />
        </div>
      </Held>
    </Cell>
  )
}
