import { duration, usd } from '../lib/format'
import { Empty, Icon, Note, SeverityBadge, Trendline } from '../ui'
import { FailureCard } from '../features/diagnosis/FailureCard'
import '../features/diagnosis/diagnosis.css'
import { groupByDetector } from '../features/insights/derive'
import { FindingsTable } from '../features/insights/FindingsTable'
import { SavingsPanel } from '../features/insights/SavingsPanel'
import '../features/insights/insights.css'
import { RunsTable } from '../features/runs/RunsTable'
import '../features/runs/runs.css'
import type {
  DiagnosisResult,
  FindingResult,
  InsightResult,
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
