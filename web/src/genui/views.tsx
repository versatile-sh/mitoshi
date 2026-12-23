import { editPlace } from '../app/address'
import { href, runHref } from '../app/route'
import { clock, duration, signedDuration, usd } from '../lib/format'
import { runIdLabel } from '../lib/runName'
import {
  Badge,
  CodeBlock,
  Delta,
  Empty,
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
import { OPEN } from '../features/fleet/pick'
import { rankInsights } from '../features/insights/derive'
import { titleOf } from '../features/insights/explain'
import { impactOf } from '../features/insights/impact'
import { insightPick } from '../features/insights/pickItem'
import type { Insight } from '../features/insights/types'
import { plainTitle } from '../features/run/insight'
import { RunsTable } from '../features/runs/RunsTable'
import '../features/runs/runs.css'
import { Fact } from './Fact'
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

const INSIGHT_ROWS = 8

const insightsOf = (repo: string): string => href({ name: 'repo', repo, tab: 'insights' })

const insightCost = (i: Insight, named: boolean): string => {
  const { value, unit } = impactOf(i)
  if (!value) return named ? i.repo : ''
  return `${named ? `${i.repo} could` : 'Could'} save ${value} ${unit}`
}

/** The insights that cost most, each a way to the page that explains it. */
export const InsightView = ({ data }: { data: InsightResult }) => {
  const insights = rankInsights(data.groups)
  if (insights.length === 0)
    return <Empty title="No insights">The detectors had nothing to say about the analysed runs.</Empty>
  const repos = [...new Set(insights.map((i) => i.repo))]
  const only = repos.length === 1 ? repos[0] : undefined
  const count =
    insights.length > INSIGHT_ROWS ? `The ${INSIGHT_ROWS} that cost most of ${insights.length}` : ''
  const from = data.analysed ? `from ${data.analysed} analysed runs` : ''
  const said = [count, from].filter(Boolean).join(', ')
  return (
    <div className="genui-stack">
      <ul className="genui-findings">
        {insights.slice(0, INSIGHT_ROWS).map((i) => {
          const cost = insightCost(i, only === undefined)
          return (
            <li key={i.key} className="genui-finding">
              <div className="genui-finding-head">
                <SeverityBadge severity={i.severity} />
                <RouteLink
                  className="genui-finding-title row-link"
                  to={editPlace(insightsOf(i.repo), (q) => q.set(OPEN, insightPick(i)))}
                >
                  {titleOf(i)}
                </RouteLink>
              </div>
              {cost ? <p className="genui-finding-save">{cost}</p> : null}
            </li>
          )
        })}
      </ul>
      <p className="muted genui-caption">
        {said ? `${said.charAt(0).toUpperCase()}${said.slice(1)}. ` : ''}
        <RouteLink className="goes" to={only === undefined ? '/insights' : insightsOf(only)}>
          {only === undefined ? 'All insights' : `All insights of ${only}`}
        </RouteLink>
      </p>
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
            <span className="genui-finding-title">{plainTitle(f)}</span>
            <span className="mono muted">{f.detector}</span>
          </div>
          {f.happened ? <p className="genui-finding-said">{f.happened}</p> : null}
          {f.action.text ? <Note icon="flag">{f.action.text}</Note> : null}
          {f.savings.seconds !== null || f.savings.usd !== null ? (
            <p className="genui-finding-save">
              Could save{' '}
              {[
                f.savings.seconds === null ? '' : duration(f.savings.seconds),
                f.savings.usd === null ? '' : usd(f.savings.usd),
              ]
                .filter(Boolean)
                .join(' and ')}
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
  data.runs.length === 0 ? (
    <Empty title="No runs" />
  ) : (
    <div className="genui-stack">
      <RunsTable runs={data.runs} />
    </div>
  )

const SECONDS = / \(s\)$/

const plainNumber = new Intl.NumberFormat('en', { maximumFractionDigits: 2 })

/** A series with the figures a person reads from it; a label that ends in "(s)" counts seconds. */
export const TrendSeriesView = ({ data }: { data: TrendSeriesResult }) => {
  const { values } = data
  const [first] = values
  const last = values.at(-1)
  if (first === undefined || last === undefined) return <Empty title="Nothing to draw yet" />
  const label = data.label.replace(SECONDS, '')
  const say = (v: number): string => (SECONDS.test(data.label) ? duration(v) : plainNumber.format(v))
  return (
    <figure className="genui-trend">
      <figcaption>{label}</figcaption>
      <Trendline
        values={values}
        label={label}
        tone={data.tone ?? 'neutral'}
        {...(data.mark === undefined ? {} : { mark: data.mark })}
      />
      <dl className="genui-facts">
        <Fact label="First" value={say(first)} />
        <Fact label="Last" value={say(last)} />
        <Fact label="Highest" value={say(Math.max(...values))} />
      </dl>
    </figure>
  )
}

export const AnalysisView = ({ data }: { data: AnalysisResult }) => {
  const { totals } = data
  const skipped = data.coverage?.skipped ?? []
  return (
    <div className="genui-stack">
      <dl className="genui-facts">
        <Fact label="Duration" value={duration(totals.wall_s)} />
        <Fact label="Machine time" value={duration(totals.runner_s)} />
        <Fact label="Waiting time" value={duration(totals.queue_s)} />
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
      <p className="genui-said">
        <RouteLink className="goes" to={runHref(data.a.run)}>
          Run {runIdLabel(data.a.run.id)}
        </RouteLink>{' '}
        took <span className="mono">{duration(data.a.wall_s)}</span>,{' '}
        <RouteLink className="goes" to={runHref(data.b.run)}>
          run {runIdLabel(data.b.run.id)}
        </RouteLink>{' '}
        took <span className="mono">{duration(data.b.wall_s)}</span> <Delta pct={pct} steady />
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
      <RouteLink className="goes" to={runHref(data.run)}>
        run {runIdLabel(data.run.id)}
      </RouteLink>{' '}
      of {data.run.repo}. Paste it into a coding agent.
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
      <div className="genui-pr">
        <p className="genui-finding-head">
          <RouteLink
            className="genui-finding-title goes"
            to={href({ name: 'pr', repo: pr.repo, number: pr.number })}
          >
            {title || `Pull request #${pr.number}`}
          </RouteLink>
          <Badge tone={stateTone(pr.state)}>{pr.state}</Badge>
          {pr.draft ? <Badge tone="neutral">draft</Badge> : null}
        </p>
        <p className="genui-finding-save">
          {title ? `#${pr.number} of ` : ''}
          {pr.repo}
        </p>
      </div>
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
                  <span className="dt-name">
                    <StatusIcon status={c.status} conclusion={c.conclusion} size={14} />
                    <span>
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
                          <Badge tone="neutral">required</Badge>
                        </>
                      ) : null}
                    </span>
                  </span>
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
