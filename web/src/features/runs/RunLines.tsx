import { runLink } from '../../app/runLink'
import { duration } from '../../lib/format'
import { runMeta, runName, runWorkflowLine } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import { ClipLink, SeverityBadge, StatusIcon, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Age } from '../overview/Age'
import { useElapsed } from './elapsed'
import '../bounded.css'
import './runs.css'

const detail = (r: RunSummary): string =>
  [runWorkflowLine(r) ?? r.workflow, ...runMeta(r), r.event].filter(Boolean).join(' · ')

const Took = ({ run }: { run: RunSummary }) => duration(useElapsed(run))

export type RunLinesProps = {
  runs: RunSummary[]
  label: string
  status?: boolean
  workflow?: boolean
  branch?: boolean
}

const classOf = (workflow: boolean, branch: boolean): string =>
  ['ln-table', branch ? 'has-branch' : '', workflow ? '' : 'no-flow'].filter(Boolean).join(' ')

/** Runs as one-line rows that end in an ellipsis; the full title, branch, event and number open in the tooltip.
 * `branch` adds the branch where the panel is wide; `workflow` off leaves out a workflow that every row shares. */
export const RunLines = ({ runs, label, status = true, workflow = true, branch = false }: RunLinesProps) => {
  return (
    <Table className={classOf(workflow, branch)} label={label} sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          {branch ? <Th className="ln-w-branch ln-opt-branch">Branch</Th> : null}
          {workflow ? <Th className="ln-w-flow ln-opt-flow">Workflow</Th> : null}
          <Th num className="ln-w-age">
            Started
          </Th>
          <Th num className="ln-w-time ln-opt-time">
            Duration
          </Th>
          <Th num className="ln-w-find ln-opt-find">
            Findings
          </Th>
        </tr>
      </thead>
      <tbody>
        {runs.map((r) => {
          const title = runName(r)
          return (
            <tr key={`${r.repo}/${r.id}/${r.attempt}`}>
              <Td label="Run">
                <span className="dt-cell">
                  {status ? <StatusIcon status={r.status} conclusion={r.conclusion} /> : null}
                  <ClipLink
                    className="ln-name row-link"
                    to={runLink(r)}
                    tip={
                      <span className="ln-tip">
                        <span>{title}</span>
                        <span className="ln-tip-meta">{detail(r)}</span>
                      </span>
                    }
                  >
                    {title}
                  </ClipLink>
                </span>
              </Td>
              {branch ? (
                <Td label="Branch" className="ln-opt-branch">
                  <ClipText className="ln-quiet mono">{r.branch ?? '–'}</ClipText>
                </Td>
              ) : null}
              {workflow ? (
                <Td label="Workflow" className="ln-opt-flow">
                  <ClipText className="ln-quiet" tip={detail(r)}>
                    {r.workflow}
                  </ClipText>
                </Td>
              ) : null}
              <Td label="Started" className="col-num mono">
                <Age at={r.created_at} />
              </Td>
              <Td label="Duration" className="col-num mono ln-opt-time">
                <Took run={r} />
              </Td>
              <Td label="Findings" className="col-num ln-opt-find">
                {r.findings > 0 && r.top_severity ? (
                  <span className="findings">
                    <span className="mono">{r.findings}</span>
                    <SeverityBadge severity={r.top_severity} />
                  </span>
                ) : (
                  <span className="muted">–</span>
                )}
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}
