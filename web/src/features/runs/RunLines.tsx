import { runLink } from '../../app/runLink'
import { runMeta, runName, runWorkflowLine } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import { ClipLink, SeverityBadge, StatusIcon, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Age } from '../overview/Age'
import { Took } from './Took'
import '../bounded.css'
import './runs.css'

const detail = (r: RunSummary): string =>
  [runWorkflowLine(r) ?? r.workflow, ...runMeta(r), r.event].filter(Boolean).join(' · ')

const where = (r: RunSummary, workflow: boolean): string =>
  [workflow ? runWorkflowLine(r) : null, r.branch].filter(Boolean).join(' · ')

export type RunLinesProps = {
  runs: RunSummary[]
  label: string
  status?: boolean
  workflow?: boolean
}

/** Runs for a panel beside others: the name of each over its workflow and branch, both cut with an ellipsis, with commit, actor and event in the tooltip.
 * `workflow` off leaves out a workflow that every row shares; findings have a column only when a run has some. */
export const RunLines = ({ runs, label, status = true, workflow = true }: RunLinesProps) => {
  const hasFindings = runs.some((r) => r.findings > 0)
  return (
    <Table className="ln-table run-lines" label={label} sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th num className="ln-w-age">
            Started
          </Th>
          <Th num className="ln-w-time ln-opt-time">
            Duration
          </Th>
          {hasFindings ? (
            <Th num className="ln-w-find ln-opt-find">
              Findings
            </Th>
          ) : null}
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
                  <span className="ln-what">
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
                    <ClipText className="ln-where" tabbable={false}>
                      {where(r, workflow)}
                    </ClipText>
                  </span>
                </span>
              </Td>
              <Td label="Started" className="col-num mono">
                <Age at={r.created_at} />
              </Td>
              <Td label="Duration" className="col-num mono ln-opt-time">
                <Took of={r} />
              </Td>
              {hasFindings ? (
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
              ) : null}
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}
