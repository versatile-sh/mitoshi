import { href, runHref } from '../app/route'
import { clock, duration, signedDuration, usd } from '../lib/format'
import { runIdLabel } from '../lib/runName'
import {
  Badge,
  CodeBlock,
  Delta,
  Empty,
  Icon,
  Note,
  RouteLink,
  SeverityBadge,
  StatusIcon,
  Table,
  Th,
  Trendline,
  type Tone,
} from '../ui'
import { FailureCard } from '../features/diagnosis/FailureCard'
import '../features/diagnosis/diagnosis.css'
import { groupByDetector } from '../features/insights/derive'
import { FindingsTable } from '../features/insights/FindingsTable'
import { SavingsPanel } from '../features/insights/SavingsPanel'
import '../features/insights/insights.css'
import { RunsTable } from '../features/runs/RunsTable'
import '../features/runs/runs.css'
import type {
  AnalysisResult,
  CompareResult,
  CompareRow,
  DiagnosisResult,
  FindingResult,
  FixPromptResult,
  InsightResult,
  LogHitsResult,
  PrChecksResult,
  RunSummaryResult,
  TrendSeriesResult,
} from './guards'
import './genui.css'

export const InsightView = ({ data }: { data: InsightResult }) => {
  const groups = groupByDetector(data.groups)
  const analysed = data.analysed ?? Math.max(0, ...data.groups.map((g) => g.runs))
  return (
    <div className="genui-stack">
      <FindingsTable groups={groups} analysed={analysed} />
      <SavingsPanel groups={groups} />
    </div>
  )
}

export const FindingView = ({ data }: { data: FindingResult }) =>
  data.findings.length === 0 ? (
    <Empty title="No findings">The analysis raised nothing at this severity.</Empty>
  ) : (
    <ul className="genui-findings">
      {data.findings.map((f) => (
        <li key={f.id} className="genui-finding">
          <div className="genui-finding-head">
            <SeverityBadge severity={f.severity} />
            <span className="genui-finding-title">{f.title}</span>
            <span className="mono muted">{f.detector}</span>
          </div>
          <Note icon="flag">{f.action.text}</Note>
          {f.savings.seconds !== null || f.savings.usd !== null ? (
            <p className="genui-finding-save mono">
              <Icon name="clock" size={12} />
              {[
                f.savings.seconds === null ? '' : duration(f.savings.seconds),
                f.savings.usd === null ? '' : usd(f.savings.usd),
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          ) : null}
        </li>
      ))}
    </ul>
  )

export const DiagnosisView = ({ data }: { data: DiagnosisResult }) =>
  data.failures.length === 0 ? (
    <Empty title="No failures">Nothing failed in this attempt.</Empty>
  ) : (
    <ul className="genui-failures">
      {data.failures.map((f) => (
        <FailureCard key={f.id} failure={f} run={data.run} />
      ))}
    </ul>
  )

export const RunSummaryView = ({ data }: { data: RunSummaryResult }) =>
  data.runs.length === 0 ? <Empty title="No runs" /> : <RunsTable runs={data.runs} />

export const TrendSeriesView = ({ data }: { data: TrendSeriesResult }) => (
  <figure className="genui-trend">
    <Trendline
      values={data.values}
      label={data.label}
      tone={data.tone ?? 'neutral'}
      {...(data.mark === undefined ? {} : { mark: data.mark })}
    />
    <figcaption className="muted">{data.label}</figcaption>
  </figure>
)

const Fact = ({ label, value }: { label: string; value: string }) => (
  <div className="genui-fact">
    <dt className="muted">{label}</dt>
    <dd className="mono">{value}</dd>
  </div>
)

export const AnalysisView = ({ data }: { data: AnalysisResult }) => {
  const { totals } = data
  const skipped = data.coverage?.skipped ?? []
  return (
    <div className="genui-stack">
      <dl className="genui-facts">
        <Fact label="Wall time" value={duration(totals.wall_s)} />
        <Fact label="Runner time" value={duration(totals.runner_s)} />
        <Fact label="Queue time" value={duration(totals.queue_s)} />
        {totals.saved_s == null ? null : <Fact label="Could save" value={duration(totals.saved_s)} />}
        {totals.cost_usd == null ? null : <Fact label="Cost" value={usd(totals.cost_usd)} />}
      </dl>
      <FindingView data={{ findings: data.findings }} />
      {skipped.length === 0 ? null : (
        <Note icon="info">
          {skipped.length} {skipped.length === 1 ? 'check was' : 'checks were'} skipped:{' '}
          {skipped.map((k) => k.id).join(', ')}.
        </Note>
      )}
    </div>
  )
}

const COMPARE_ROWS = 12

const movers = (rows: CompareRow[]): CompareRow[] =>
  rows.toSorted((a, b) => Math.abs(b.delta_s ?? 0) - Math.abs(a.delta_s ?? 0)).slice(0, COMPARE_ROWS)

const seconds = (v: number | null): string => (v === null ? '–' : duration(v))

const CompareTable = ({ rows, label, named }: { rows: CompareRow[]; label: string; named: boolean }) =>
  rows.length === 0 ? null : (
    <Table label={label} bleed={false} density="tight">
      <thead>
        <tr>
          <Th>{named ? 'Step' : 'Job'}</Th>
          <Th num>Before</Th>
          <Th num>After</Th>
          <Th num>Change</Th>
        </tr>
      </thead>
      <tbody>
        {movers(rows).map((r) => (
          <tr key={`${r.job}\u0000${r.step ?? ''}`}>
            <td className="genui-cell-name">
              {named && r.step !== undefined ? (
                <>
                  <span>{r.step}</span> <span className="muted">{r.job}</span>
                </>
              ) : (
                r.job
              )}
            </td>
            <td className="col-num mono">{seconds(r.a_s)}</td>
            <td className="col-num mono">{seconds(r.b_s)}</td>
            <td className="col-num">
              {r.delta_s === null ? (
                <span className="muted">–</span>
              ) : (
                <span className="genui-change mono">
                  {signedDuration(r.delta_s)} <Delta pct={r.delta_pct} steady />
                </span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )

export const CompareView = ({ data }: { data: CompareResult }) => {
  const pct = data.a.wall_s > 0 ? ((data.b.wall_s - data.a.wall_s) / data.a.wall_s) * 100 : null
  return (
    <div className="genui-stack">
      <p className="genui-compare-head">
        <RouteLink className="mono" to={runHref(data.a.run)}>
          {runIdLabel(data.a.run.id)}
        </RouteLink>
        <Icon name="arrow-right" size={12} />
        <RouteLink className="mono" to={runHref(data.b.run)}>
          {runIdLabel(data.b.run.id)}
        </RouteLink>
        <span className="mono">
          {duration(data.a.wall_s)} to {duration(data.b.wall_s)}
        </span>
        <Delta pct={pct} steady />
      </p>
      <CompareTable rows={data.jobs} label="Jobs compared" named={false} />
      <CompareTable rows={data.steps} label="Steps compared" named />
    </div>
  )
}

export const FixPromptView = ({ data }: { data: FixPromptResult }) => (
  <div className="genui-stack genui-prompt">
    <CodeBlock code={data.prompt} label="fix prompt" />
    <p className="muted genui-caption">
      For{' '}
      <RouteLink className="mono" to={runHref(data.run)}>
        {data.run.repo} {runIdLabel(data.run.id)}
      </RouteLink>
      . Paste it into a coding agent.
    </p>
  </div>
)

const LOG_LINES = 20

const levelTone = (level: string): Tone =>
  level === 'error' ? 'danger' : level === 'warn' ? 'warn' : 'neutral'

export const LogHitsView = ({ data }: { data: LogHitsResult }) =>
  data.lines.length === 0 ? (
    <Empty title="No matching log lines" />
  ) : (
    <div className="genui-stack">
      <ul className="genui-logs">
        {data.lines.slice(0, LOG_LINES).map((l, i) => (
          <li key={`${l.run_id}:${l.job_id ?? l.job}:${l.t}:${i}`} className="genui-log">
            <div className="genui-log-head">
              <Badge tone={levelTone(l.level)}>{l.level}</Badge>
              <time className="mono muted" dateTime={l.t}>
                {clock(l.t)}
              </time>
              <RouteLink
                className="genui-log-where row-link"
                to={runHref(
                  { repo: l.repo, id: l.run_id, attempt: l.attempt },
                  l.job_id === undefined ? {} : { job: l.job_id, pane: 'logs' },
                )}
              >
                {[l.workflow, l.job, l.step].filter(Boolean).join(' / ')}
              </RouteLink>
            </div>
            <code className="genui-log-text">{l.text}</code>
          </li>
        ))}
      </ul>
      <p className="muted genui-caption">
        Showing {Math.min(data.lines.length, LOG_LINES)} of {data.total} matching lines.
      </p>
    </div>
  )

const stateTone = (state: string): Tone =>
  state === 'open' ? 'ok' : state === 'merged' ? 'accent' : 'neutral'

export const PrChecksView = ({ data }: { data: PrChecksResult }) => {
  const { pr } = data
  const title = data.title ?? pr.title ?? ''
  return (
    <div className="genui-stack">
      <p className="genui-pr-head">
        <RouteLink className="mono" to={href({ name: 'pr', repo: pr.repo, number: pr.number })}>
          {pr.repo}#{pr.number}
        </RouteLink>
        <Badge tone={stateTone(pr.state)}>{pr.state}</Badge>
        {pr.draft ? <Badge tone="neutral">draft</Badge> : null}
        {title ? <span className="genui-pr-title">{title}</span> : null}
      </p>
      {data.checks.length === 0 ? (
        <Empty title="No checks" />
      ) : (
        <Table label="Checks" bleed={false} density="tight">
          <thead>
            <tr>
              <Th>Check</Th>
              <Th num>Time</Th>
            </tr>
          </thead>
          <tbody>
            {data.checks.map((c) => (
              <tr key={c.id}>
                <td className="genui-cell-name">
                  <StatusIcon status={c.status} conclusion={c.conclusion} size={14} />{' '}
                  {c.run_id === undefined ? (
                    c.name
                  ) : (
                    <RouteLink
                      className="row-link"
                      to={runHref(
                        { repo: pr.repo, id: c.run_id, attempt: 0 },
                        c.job_id === undefined ? {} : { job: c.job_id },
                      )}
                    >
                      {c.name}
                    </RouteLink>
                  )}
                  {c.required ? (
                    <>
                      {' '}
                      <Badge tone="info">required</Badge>
                    </>
                  ) : null}
                </td>
                <td className="col-num mono">{duration(c.duration_s)}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
      {data.truncated && data.checks_total !== undefined ? (
        <p className="muted genui-caption">
          Showing {data.checks.length} of {data.checks_total} checks.
        </p>
      ) : null}
    </div>
  )
}
