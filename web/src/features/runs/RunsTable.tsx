import { useRef } from 'react'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { duration, plural, shortSha } from '../../lib/format'
import { runName, runWorkflowLine } from '../../lib/runName'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import '../run/parts.css'
import {
  Badge,
  ShareStack,
  Chip,
  ClipLink,
  Delta,
  Meter,
  RepoName,
  RouteLink,
  SeverityBadge,
  StatusIcon,
  Table,
  Td,
  Th,
  RelativeTime,
  useFlip,
} from '../../ui'
import { outcomeShares, progressTone } from '../shares/outcomes'
import { RepoMark } from '../fleet/RepoMark'
import './runs.css'

/** Workflow runs; `showRepo` adds the repository column for a list that spans repositories. */
export const RunsTable = ({
  runs,
  showRepo = false,
  className,
}: {
  runs: RunSummary[]
  showRepo?: boolean
  className?: string
}) => {
  const now = useNow(runs.some((r) => r.status !== 'completed') ? 1000 : RELATIVE_TICK_MS)
  const elapsedOf = (run: RunSummary) =>
    run.status !== 'completed'
      ? Math.max(run.duration_s, (now - Date.parse(run.created_at)) / 1000)
      : run.duration_s
  const longest = runs.reduce((max, run) => Math.max(max, elapsedOf(run)), 1)
  const outcomes = outcomeShares(runs).filter((o) => o.value > 0)
  const mix = useRef<HTMLDivElement>(null)
  useFlip(
    mix,
    outcomes.map((o) => o.key),
  )
  const classes = ['runs-table', showRepo ? 'has-repo' : null, className ?? null].filter(Boolean).join(' ')
  return (
    <>
      <div className="runs-mix" ref={mix}>
        <span className="mono">{plural(runs.length, 'visible run')}</span>
        <ShareStack data={outcomes} label="Visible run outcomes" legend={false} />
        {outcomes.map((o) => (
          <Badge key={o.key} tone={o.tone ?? 'neutral'}>
            {o.value} {o.label}
          </Badge>
        ))}
      </div>
      <Table className={classes} density="default" sticky stack>
        <thead>
          <tr>
            <Th tip="Title, workflow, branch and event of the run" className="col-main">
              Run
            </Th>
            {showRepo ? (
              <Th tip="The repository the run belongs to" className="col-repo">
                Repository
              </Th>
            ) : null}
            <Th tip="When the run was created" num>
              Started
            </Th>
            <Th
              tip="Wall time so far, and the change against the median of earlier runs of the same workflow"
              num
            >
              Duration
            </Th>
            <Th tip="Jobs finished out of all jobs of this attempt" num>
              Job progress
            </Th>
            <Th
              tip="Findings and the most severe one. A run is analysed when you open it, so a dash can also mean not analysed yet."
              num
            >
              Findings
            </Th>
          </tr>
        </thead>
        <tbody>
          {runs.map((r) => {
            const running = r.status !== 'completed'
            const elapsed = elapsedOf(r)
            return (
              <tr key={`${r.repo}-${r.id}-${r.attempt}`} className={running ? 'is-running' : undefined}>
                <Td className="col-run col-main">
                  <StatusIcon status={r.status} conclusion={r.conclusion} />
                  <div className="row-text">
                    <ClipLink className="row-title row-link" tip={runName(r)} to={runLink(r)}>
                      {runName(r)}
                    </ClipLink>
                    <span className="row-meta">
                      {runWorkflowLine(r) ? (
                        <span className="truncate" title={r.workflow}>
                          {runWorkflowLine(r)}
                        </span>
                      ) : null}
                      {r.branch ? <Chip icon="branch">{r.branch}</Chip> : null}
                      {r.sha ? <Chip icon="commit">{shortSha(r.sha)}</Chip> : null}
                      {r.actor ? <span className="truncate">{r.actor}</span> : null}
                      {r.event ? <span>{r.event}</span> : null}
                    </span>
                  </div>
                </Td>
                {showRepo ? (
                  <Td label="Repository" className="col-repo">
                    <span className="dt-name run-repo">
                      <RepoMark repo={r.repo} size="sm" />
                      <RouteLink to={href({ name: 'repo', repo: r.repo, tab: 'runs' })}>
                        <RepoName repo={r.repo} />
                      </RouteLink>
                    </span>
                  </Td>
                ) : null}
                <Td label="Started" className="col-num mono muted">
                  <RelativeTime at={r.created_at} now={now} />
                </Td>
                <Td label="Duration" className="col-num col-figure mono">
                  {r.trend && (r.trend.verdict === 'worse' || r.trend.verdict === 'better') ? (
                    <Delta pct={r.trend.delta_pct} verdict={r.trend.verdict} />
                  ) : null}
                  <span className="run-duration">
                    <span>{duration(elapsed)}</span>
                    <Meter
                      value={(100 * elapsed) / longest}
                      label={`${duration(elapsed)}; longest visible run ${duration(longest)}`}
                      tone="accent"
                    />
                  </span>
                </Td>
                <Td label="Jobs" className="col-num col-jobs">
                  {r.jobs_total > 0 ? (
                    <span className="run-jobs">
                      <Meter
                        label={`${r.jobs_done} of ${r.jobs_total} jobs done`}
                        value={(100 * r.jobs_done) / r.jobs_total}
                        tone={progressTone(r)}
                      />
                      <span className="mono muted">
                        {r.jobs_done}/{r.jobs_total} done
                      </span>
                    </span>
                  ) : (
                    <span className="muted">–</span>
                  )}
                </Td>
                <Td label="Findings" className="col-num col-findings">
                  {r.findings > 0 ? (
                    <span className="findings">
                      <span className="mono">{r.findings}</span>
                      {r.top_severity && (
                        <>
                          <span className="muted">top</span>
                          <SeverityBadge severity={r.top_severity} />
                        </>
                      )}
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
    </>
  )
}
