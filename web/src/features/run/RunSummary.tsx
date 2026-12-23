import { href } from '../../app/route'
import { useRoomForLists } from '../../lib/media'
import type { RunView } from '../../model/types'
import { Cell, LIST_ROWS, Note, capped } from '../../ui'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useExtensionParts } from '../extensions/parts'
import { ROOM_ROWS } from '../fleet/room'
import { InsightBrief, rankInsights } from './Insights'
import { JobsList } from './JobsList'
import { Moving } from './Moving'
import { RunStats } from './RunStats'
import { withFinding, withTab, type RunRoute } from './tabs'

export type RunSummaryProps = {
  view: RunView
  route: RunRoute
  onSelect: (id: number) => void
}

/** The figures of a run, then its jobs and what to fix first. With room under the figures the lists are whole and scroll in their panels; without it they show their first rows and only the page scrolls. */
export const RunSummary = ({ view, route, onSelect }: RunSummaryProps) => {
  const added = useExtensionParts().panels.some((p) => p.on.includes('run'))
  const fits = useRoomForLists(ROOM_ROWS)
  const room = fits && !added
  const { rows: top, hidden } = capped(rankInsights(view))
  const findings = view.analysis.findings ?? []
  const insights = href(withTab(route, 'insights'))
  return (
    <div className="pane pane-summary fill-host">
      <RunStats view={view} />
      {top.length ? null : (
        <Note icon="check">
          {view.run.status === 'completed'
            ? 'Nothing to fix: every check that had its data found nothing.'
            : 'Nothing to fix so far. The checks run again each time a job ends.'}
        </Note>
      )}
      <div className={`panel-frame${room ? '' : ' is-whole'}${top.length ? ' has-top' : ''}`}>
        <Moving view={view}>
          {(d) => (
            <JobsList
              id="jobs-summary"
              view={view}
              drift={d}
              selected={null}
              onSelect={onSelect}
              preview={{ rows: room ? Infinity : LIST_ROWS, to: href(withTab(route, 'jobs')) }}
            />
          )}
        </Moving>
        {top.length ? (
          <Cell
            id="top-insights"
            size={room ? 'fill' : 'grow'}
            title="Top insights"
            meta={`${top.length} of ${findings.length}`}
            info="The findings that matter most, worst first. Each row names what to fix and the time it could save; hover it for what happened, and open it for where the run is now, where it could be, and what to do."
            {...(hidden > 0 ? { seeAll: { to: insights, label: `All ${findings.length}` } } : {})}
            menu={{ data: top }}
          >
            <InsightBrief list={top} to={(f) => href(withFinding(route, f.id))} />
          </Cell>
        ) : null}
      </div>
      <ExtensionPanels on="run" repo={view.run.repo} id={view.run.id} attempt={view.run.attempt} />
    </div>
  )
}
