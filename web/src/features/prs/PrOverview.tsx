import { href } from '../../app/route'
import { useRoomForLists } from '../../lib/media'
import type { RunSummary } from '../../model/types'
import { Cell, ErrorState, Skeleton } from '../../ui'
import { ROOM_ROWS } from '../fleet/room'
import { baseDelta, toGreen, type BaseDelta, type WorkflowDelta } from './baseline'
import { figuresOf, workflowTree } from './derive'
import type { SilentHead } from './head'
import { lastPipelineTab } from './pipeline'
import { PrAbout } from './PrAbout'
import { PrChecks } from './PrChecks'
import { PrTiles, PrTilesSkeleton, PrTimes } from './PrTiles'
import type { TestsSum } from './tests'
import type { PrContext, PrDetail } from './types'
import type { Verdict } from './verdict'

/** What each run took against the base branch, by the id of the run; empty while there is only one of them, because the tile of the wall time says it already. */
export const deltasOf = (delta: BaseDelta | null): Map<number, WorkflowDelta> =>
  new Map(delta && delta.workflows.length > 1 ? delta.workflows.map((w) => [w.run, w]) : [])

export type PrOverviewProps = {
  data: PrDetail
  verdict: Verdict
  silent: SilentHead | null
  followed: RunSummary[] | undefined
  context: PrContext | undefined
  tests: TestsSum
  now: number
}

/** Whether a pull request can merge and why, what its checks took, then every check beside what the pull request is. With room under the figures both lists scroll in their panels; without it they are whole and only the page scrolls. */
export const PrOverview = ({ data, verdict, silent, followed, context, tests, now }: PrOverviewProps) => {
  const room = useRoomForLists(ROOM_ROWS)
  const { pr } = data
  const { repo, number } = pr
  const figures = silent ? null : figuresOf(data)
  const delta = followed ? baseDelta(data, followed) : null
  const nodes = workflowTree(data)
  const first = nodes.find((n) => n.runId !== null)?.runId
  return (
    <div className="pane fill-host">
      <PrTiles
        conditions={verdict.conditions}
        tests={tests}
        to={{
          checks: first ? href({ name: 'pr', repo, number, tab: lastPipelineTab(), run: first }) : null,
          tests: href({ name: 'pr', repo, number, tab: 'tests' }),
        }}
      />
      {figures ? <PrTimes figures={figures} delta={delta} green={toGreen(data, context, now)} /> : null}
      <div className={room ? 'panel-frame pr-frame' : 'panel-frame pr-frame is-whole'}>
        <PrChecks
          nodes={nodes}
          checks={data.checks}
          pr={pr}
          silent={silent}
          deltas={deltasOf(delta)}
          room={room}
          now={now}
        />
        <PrAbout pr={pr} context={context} room={room} now={now} />
      </div>
    </div>
  )
}

/** The same places while the pull request loads. */
export const PrOverviewSkeleton = ({ error, onRetry }: { error: unknown; onRetry: () => void }) => {
  const size = useRoomForLists(ROOM_ROWS) ? 'fill' : 'grow'
  return (
    <div className="pane fill-host">
      <PrTilesSkeleton />
      <div className={size === 'fill' ? 'panel-frame pr-frame' : 'panel-frame pr-frame is-whole'}>
        <Cell id="pr-checks" size={size} title="Checks">
          {error ? <ErrorState error={error} onRetry={onRetry} /> : <Skeleton lines={8} />}
        </Cell>
        <Cell id="pr-about" size={size} title="Details">
          <Skeleton lines={8} />
        </Cell>
      </div>
    </div>
  )
}
