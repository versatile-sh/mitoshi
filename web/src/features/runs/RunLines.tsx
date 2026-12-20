import { runLink } from '../../app/runLink'
import { duration } from '../../lib/format'
import { runMeta, runName, runWorkflowLine } from '../../lib/runName'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { ClipLink, SeverityBadge, StatusIcon, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Age } from '../overview/Age'
import '../bounded.css'
import './runs.css'

const detail = (r: RunSummary): string =>
  [runWorkflowLine(r) ?? r.workflow, ...runMeta(r), r.event].filter(Boolean).join(' · ')

/** Runs as one-line rows (status, title, workflow, started, duration, findings) that end in an ellipsis; the full title and the branch, event and number open in the tooltip. */
export const RunLines = ({
  runs,
  label,
  status = true,
}: {
  runs: RunSummary[]
  label: string
  status?: boolean
}) => {
  const now = useNow(runs.some((r) => r.status !== 'completed') ? 1000 : RELATIVE_TICK_MS)
  return (
    <Table className="ln-table" label={label} sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th className="ln-w-flow ln-opt-flow">Workflow</Th>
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
          const running = r.status !== 'completed'
          const elapsed = running
            ? Math.max(r.duration_s, (now - Date.parse(r.created_at)) / 1000)
            : r.duration_s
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
              <Td label="Workflow" className="ln-opt-flow">
                <ClipText className="ln-quiet" tip={detail(r)}>
                  {r.workflow}
                </ClipText>
              </Td>
              <Td label="Started" className="col-num mono">
                <Age at={r.created_at} />
              </Td>
              <Td label="Duration" className="col-num mono ln-opt-time">
                {duration(elapsed)}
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
