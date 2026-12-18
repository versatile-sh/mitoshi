import { href } from '../../app/route'
import { duration } from '../../lib/format'
import { Cell, Empty, Meter, Tip } from '../../ui'
import type { PipelineStat } from '../fleet/types'
import type { DayStat } from './derive'

export const MedianByWorkflow = ({ stats }: { stats: PipelineStat[] }) => {
  const top = Math.max(1, ...stats.map((s) => s.p50_s))
  return (
    <Cell
      id="trends-median"
      title="Median duration by workflow"
      info="The median duration of finished runs of each workflow, slowest first. The bar is relative to the slowest workflow shown."
      meta={`${stats.length} workflows`}
      data={stats.map((s) => ({
        repo: s.repo,
        workflow: s.workflow,
        p50_s: s.p50_s,
        max_s: s.max_s,
        runs: s.runs,
      }))}
    >
      {stats.length === 0 ? (
        <Empty title="No finished runs">
          Medians appear once a workflow has finished a run in this time range.
        </Empty>
      ) : (
        <div className="dt-wrap">
          <table className="dt">
            <thead>
              <tr>
                <th scope="col">Workflow</th>
                <th scope="col">Median</th>
                <th scope="col" className="col-num">
                  <Tip tip="The longest finished run">Max</Tip>
                </th>
                <th scope="col" className="col-num">
                  Runs
                </th>
              </tr>
            </thead>
            <tbody>
              {stats.map((s) => (
                <tr key={`${s.repo}/${s.workflow}`}>
                  <td className="trends-name">
                    <a href={href({ name: 'runs', repo: s.repo })} title={`${s.repo} / ${s.workflow}`}>
                      {s.workflow}
                    </a>
                    <span className="dt-owner mono" title={s.repo}>
                      {s.repo}
                    </span>
                  </td>
                  <td className="trends-bar-cell">
                    <span className="trends-bar">
                      <Meter label={`Median ${duration(s.p50_s)}`} value={(100 * s.p50_s) / top} />
                      <span className="mono">{duration(s.p50_s)}</span>
                    </span>
                  </td>
                  <td className="col-num mono">{duration(s.max_s)}</td>
                  <td className="col-num mono">{s.runs}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Cell>
  )
}

const H = 96

export const FailureByDay = ({ days }: { days: DayStat[] }) => {
  const peak = Math.max(0, ...days.map((d) => d.rate ?? 0))
  const first = days[0]
  const last = days[days.length - 1]
  return (
    <Cell
      id="trends-failure-rate"
      title="Failure rate by day"
      info="Failed runs over finished runs per UTC day, cancelled runs left out. A gap is a day without finished runs."
      meta={days.length ? `peak ${Math.round(peak)}%` : undefined}
      data={days}
    >
      {days.length === 0 ? (
        <Empty title="No finished runs">The failure rate appears once runs finish in this time range.</Empty>
      ) : (
        <figure className="trends-days">
          <svg
            viewBox={`0 0 ${days.length * 14} ${H}`}
            preserveAspectRatio="none"
            role="img"
            aria-label={`Failure rate per day, peak ${Math.round(peak)}%`}
          >
            <line className="trends-grid" x1={0} x2={days.length * 14} y1={0.5} y2={0.5} />
            <line className="trends-grid" x1={0} x2={days.length * 14} y1={H / 2} y2={H / 2} />
            {days.map((d, i) => {
              const h = d.rate === null ? 0 : Math.max(d.rate > 0 ? 2 : 0, (d.rate / 100) * (H - 2))
              return (
                <g key={d.day}>
                  <rect className="trends-hit" x={i * 14} y={0} width={14} height={H}>
                    <title>
                      {d.finished === 0
                        ? `${d.day}: no finished runs`
                        : `${d.day}: ${d.failed} of ${d.finished} failed (${Math.round(d.rate ?? 0)}%)`}
                    </title>
                  </rect>
                  <rect className="trends-day-bar" x={i * 14 + 2} y={H - h} width={10} height={h} rx={1} />
                </g>
              )
            })}
          </svg>
          <figcaption className="trends-axis mono">
            <span>{first?.day}</span>
            <span>100% at the top</span>
            <span>{last?.day}</span>
          </figcaption>
        </figure>
      )}
    </Cell>
  )
}
