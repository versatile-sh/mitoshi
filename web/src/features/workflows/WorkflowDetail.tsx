import { skipToken } from '@reduxjs/toolkit/query'
import { Suspense } from 'react'
import { replacePlace } from '../../app/address'
import { WorkflowFileView } from '../../app/pages'
import { href, type WorkflowView } from '../../app/route'
import { shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Cell, CopyButton, Empty, LinkButton, RouteLink, Segmented, Skeleton } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { useRunWorkflowQuery } from '../run/workflowApi'
import { RunLines } from '../runs/RunLines'
import { hasFile, type WorkflowRow } from './derive'
import { TriggerLine } from './TriggerLine'
import { useTriggers } from './useTriggers'

export type WorkflowDetailProps = {
  repo: string
  row: WorkflowRow
  view: WorkflowView
  now: number
  alone: boolean
}

/** What starts the workflow. Its line stands before the file was read, so the runs under it do not move. */
const Starts = ({ row, now }: { row: WorkflowRow; now: number }) => {
  const filed = hasFile(row)
  const read = filed && !row.disabled && row.last !== null
  const { triggers, known, failed } = useTriggers(row.last, read)
  if (known) return <TriggerLine triggers={triggers} now={now} />
  if (filed && !read) return null
  return (
    <p className="wf-starts muted">
      {filed
        ? failed
          ? 'Its file could not be read, so what starts it is not known.'
          : null
        : 'GitHub runs it without a file in the repository.'}
    </p>
  )
}

const Runs = ({ row, now }: { row: WorkflowRow; now: number }) => (
  <>
    <Starts row={row} now={now} />
    {row.runs.length > 0 ? (
      <RunLines runs={row.runs} label={`Runs of ${row.name}`} workflow={false} />
    ) : (
      <NothingInRange
        title="No run in this range"
        why="This workflow did not start inside the selected time range."
      />
    )}
  </>
)

/** The selected workflow: its runs in the range with what starts it, or its file, as the URL says. A workflow without a file shows its runs. */
export const WorkflowDetail = ({ repo, row, view, now, alone }: WorkflowDetailProps) => {
  const { last } = row
  const filed = hasFile(row)
  const reading = filed && view === 'file'
  const { data: file } = useRunWorkflowQuery(
    last && reading ? { repo: last.repo, id: last.id, attempt: last.attempt } : skipToken,
  )
  const show = (next: WorkflowView): void =>
    replacePlace(
      href({
        name: 'repo',
        repo,
        tab: 'workflows',
        workflow: row.key,
        ...(next === 'runs' ? {} : { view: next }),
      }),
    )
  const link = safeHref(file?.url)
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
        ) : filed && row.path ? (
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
          {filed ? (
            <Segmented
              label="What to show of the workflow"
              value={view}
              options={[
                { value: 'runs', label: 'Runs' },
                { value: 'file', label: 'File' },
              ]}
              onChange={show}
            />
          ) : null}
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
          The file is read at the commit of the last run, and no run of this workflow was read yet.
        </Empty>
      )}
    </Cell>
  )
}
