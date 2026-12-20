import { lazy, Suspense } from 'react'
import { href, replaceHash, type WorkflowView } from '../../app/route'
import { Badge, Note, Segmented, Skeleton } from '../../ui'
import { RunsTable } from '../runs/RunsTable'
import type { WorkflowRow } from './derive'
import { TriggerChips } from './TriggerChips'
import { useTriggers } from './useTriggers'

const WorkflowFileView = lazy(() => import('./WorkflowFileView').then((m) => ({ default: m.WorkflowFileView })))

/** The selected workflow: its triggers, then its runs in the range or its file, as the URL says. */
export const WorkflowDetail = ({
  repo,
  row,
  view,
  now,
}: {
  repo: string
  row: WorkflowRow
  view: WorkflowView
  now: number
}) => {
  const { triggers, known } = useTriggers(row.last, !row.disabled)
  const go = (next: WorkflowView): void =>
    replaceHash(
      href({ name: 'repo', repo, tab: 'workflows', workflow: row.key, ...(next === 'runs' ? {} : { view: next }) }),
    )
  return (
    <div className="wf-detail">
      <header className="wf-detail-head">
        <div className="wf-detail-title">
          <h3>{row.name}</h3>
          {row.disabled ? <Badge tone="warn">disabled</Badge> : null}
        </div>
        {row.path ? <span className="mono muted">{row.path}</span> : null}
        {known ? <TriggerChips triggers={triggers} now={now} detail /> : null}
        <Segmented
          label="Workflow view"
          value={view}
          options={[
            { value: 'runs', label: `Runs ${row.runs.length}` },
            { value: 'file', label: 'File' },
          ]}
          onChange={go}
        />
      </header>
      {view === 'file' ? (
        row.last ? (
          <Suspense fallback={<Skeleton lines={10} />}>
            <WorkflowFileView run={row.last} workflow={row.name} />
          </Suspense>
        ) : (
          <Note icon="info">This workflow has no run yet, so there is no commit to read its file at.</Note>
        )
      ) : row.runs.length > 0 ? (
        <RunsTable runs={row.runs} className="wf-runs" />
      ) : (
        <Note icon="info">No run of this workflow in the selected time range.</Note>
      )}
    </div>
  )
}
