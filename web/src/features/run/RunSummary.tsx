import { href } from '../../app/route'
import { useRoomForLists } from '../../lib/media'
import type { Run, RunView } from '../../model/types'
import { Cell, LIST_ROWS, Note, Skeleton, capped } from '../../ui'
import type { Failure } from '../diagnosis/types'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useExtensionParts } from '../extensions/parts'
import { ROOM_ROWS } from '../fleet/room'
import { fixesOf } from './fixes'
import { LongestPath } from './LongestPath'
import { RunStats } from './RunStats'
import { withTab, type RunRoute } from './tabs'
import { WhatToFix } from './WhatToFix'

const nothingToFix = ({ status, conclusion }: Run, notes: number): string => {
  if (status !== 'completed') return 'Nothing to fix so far. This is looked at again each time a job ends.'
  const clean =
    conclusion === 'cancelled'
      ? 'Nothing to fix in what ran before this run was cancelled.'
      : 'Nothing to fix: no failure, no waste and no slowdown in what could be measured.'
  if (notes === 0) return clean
  return `${clean} ${notes === 1 ? 'Its one insight only describes' : `Its ${notes} insights only describe`} the run.`
}

export type RunSummaryProps = { view: RunView; route: RunRoute; failures: readonly Failure[] | null }

/** The figures of a run, then where its time went and what to fix first. `failures` is null while the reasons of a failed run are being read. With room under the figures the lists are whole and scroll in their panels; without it they show their first rows and only the page scrolls. */
export const RunSummary = ({ view, route, failures }: RunSummaryProps) => {
  const added = useExtensionParts().panels.some((p) => p.on.includes('run'))
  const fits = useRoomForLists(ROOM_ROWS)
  const rows = fits && !added ? Infinity : LIST_ROWS
  const fixes = fixesOf(view, failures ?? [], route)
  const { rows: list, hidden } = capped(fixes.list, rows)
  const clean = failures !== null && list.length === 0
  return (
    <div className="pane pane-summary fill-host">
      <RunStats view={view} />
      {clean ? <Note icon="check">{nothingToFix(view.run, fixes.notes)}</Note> : null}
      <div className={`panel-frame${rows === Infinity ? '' : ' is-whole'}${clean ? '' : ' has-top'}`}>
        <LongestPath view={view} route={route} rows={rows} />
        {clean ? null : (
          <Cell
            id="top-insights"
            size={rows === Infinity ? 'fill' : 'grow'}
            title="What to fix first"
            info="What broke this run, if anything did, then what would make it faster or cheaper, the worst first. Open a row for what happened and what to do."
            {...(hidden > 0
              ? { seeAll: { to: href(withTab(route, 'insights')), label: 'All insights' } }
              : {})}
            menu={{ data: list }}
          >
            {failures === null ? <Skeleton lines={4} /> : <WhatToFix list={list} rest={fixes.rest} />}
          </Cell>
        )}
      </div>
      <ExtensionPanels on="run" repo={view.run.repo} id={view.run.id} attempt={view.run.attempt} />
    </div>
  )
}
