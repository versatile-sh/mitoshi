import { skipToken } from '@reduxjs/toolkit/query'
import { lazy, Suspense } from 'react'
import { href, replaceHash, type WorkflowView } from '../../app/route'
import { shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Cell, CopyButton, Empty, LinkButton, RouteLink, Segmented, Skeleton } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { useRunWorkflowQuery } from '../run/workflowApi'
import { RunLines } from '../runs/RunLines'
import type { WorkflowRow } from './derive'
import { TriggerLine } from './TriggerLine'
import { useTriggers } from './useTriggers'

const WorkflowFileView = lazy(() =>
  import('./WorkflowFileView').then((m) => ({ default: m.WorkflowFileView })),
)

export type WorkflowDetailProps = {
  repo: string
  row: WorkflowRow
  view: WorkflowView
  now: number
  alone: boolean
}

const Runs = ({ row, now }: { row: WorkflowRow; now: number }) => {
  const { triggers, known } = useTriggers(row.last, !row.disabled)
  return (
    <>
      {known ? <TriggerLine triggers={triggers} now={now} /> : null}
      {row.runs.length > 0 ? (
        <RunLines runs={row.runs} label={`Runs of ${row.name}`} workflow={false} branch />
      ) : (
        <NothingInRange
          title="No run in this range"
          why="This workflow did not start inside the selected time range."
        />
      )}
    </>
  )
}

/** The selected workflow: its runs in the range with what starts it, or its file, as the URL says. */
export const WorkflowDetail = ({ repo, row, view, now, alone }: WorkflowDetailProps) => {
  const { last } = row
  const { data: file } = useRunWorkflowQuery(
    last && view === 'file' ? { repo: last.repo, id: last.id, attempt: last.attempt } : skipToken,
  )
  const show = (next: WorkflowView): void =>
    replaceHash(
      href({
        name: 'repo',
        repo,
        tab: 'workflows',
        workflow: row.key,
        ...(next === 'runs' ? {} : { view: next }),
      }),
    )
  const link = safeHref(file?.url)
  const reading = view === 'file'
  return (
    <Cell
      id="workflow"
      size="fill"
      body="list"
      title={row.name}
      meta={
        reading && file ? (
          <span className="mono">
            {file.path} · {shortSha(file.sha)}
          </span>
        ) : row.path ? (
          <span className="mono">{row.path}</span>
        ) : undefined
      }
      data={row.runs}
      actions={
        <>
          {alone ? (
            <RouteLink to={href({ name: 'repo', repo, tab: 'workflows' })}>All workflows</RouteLink>
          ) : null}
          {reading && file ? <CopyButton text={file.text} subject="workflow file" /> : null}
          {reading && link ? (
            <LinkButton href={link} icon="external" external label="Open the workflow file on GitHub">
              Open on GitHub
            </LinkButton>
          ) : null}
          <Segmented
            label="What to show of the workflow"
            value={view}
            options={[
              { value: 'runs', label: 'Runs' },
              { value: 'file', label: 'File' },
            ]}
            onChange={show}
          />
        </>
      }
    >
      {!reading ? (
        <Runs row={row} now={now} />
      ) : last ? (
        <Suspense fallback={<Skeleton lines={10} />}>
          <WorkflowFileView run={last} workflow={row.name} />
        </Suspense>
      ) : (
        <Empty title="No file to show yet">
          The file is read at the commit of the last run, and this workflow never ran.
        </Empty>
      )}
    </Cell>
  )
}
