import { Fragment } from 'react'
import { href } from '../../app/route'
import { duration, relative, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, Empty, SeverityBadge } from '../../ui'
import { detectorNames, type DetectorGroup } from './types'

const saves = (seconds: number | null, cost: number | null): string =>
  seconds === null && cost === null
    ? '–'
    : [seconds === null ? '' : duration(seconds), cost === null ? '' : usd(cost)].filter(Boolean).join(' · ')

export const FindingsTable = ({ groups, analysed }: { groups: DetectorGroup[]; analysed: number }) => {
  const now = useNow()
  return (
    <Cell
      id="insights-findings"
      scroll
      title="Findings by detector"
      info="Findings of the analysed runs in the selected time range, grouped by the detector that raised them and by where they happen, sorted by the time they could save. The server analyses the most recent runs that have findings."
      meta={`from ${analysed} analysed runs`}
      data={groups.map((g) => ({
        detector: g.detector,
        count: g.count,
        repos: g.repos,
        severity: g.severity,
        saves_s: g.seconds,
        saves_usd: g.usd,
        locations: g.groups.map((f) => ({
          title: f.title,
          repo: f.repo,
          workflow: f.workflow,
          target: f.target,
          count: f.count,
          runs: f.runs,
          trend: f.trend,
          worst_run: f.worst.run_id,
        })),
      }))}
    >
      {groups.length === 0 ? (
        <Empty title="Nothing to fix">
          The detectors found nothing in the latest runs. They check shard balance, the critical path,
          duplicate work, queue and setup time, cache misses, runner saturation, timeouts, regressions and
          cost.
        </Empty>
      ) : (
        <div className="dt-wrap">
          <table className="dt insights-table">
            <thead>
              <tr>
                <th scope="col">Finding</th>
                <th scope="col">Repository</th>
                <th scope="col">Seen</th>
                <th scope="col">Worst run</th>
                <th scope="col" className="col-num">
                  Could save
                </th>
              </tr>
            </thead>
            <tbody>
              {groups.map((g) => (
                <Fragment key={g.detector}>
                  <tr className="dt-group">
                    <td colSpan={5}>
                      <span className="insights-group">
                        <span className="mono">{g.detector}</span>
                        <span className="muted">{detectorNames[g.detector] ?? ''}</span>
                        <span className="mono muted">
                          {g.count} {g.count === 1 ? 'finding' : 'findings'}
                        </span>
                        <span className="mono insights-group-saves">
                          {saves(g.seconds || null, g.usd || null)}
                        </span>
                      </span>
                    </td>
                  </tr>
                  {g.groups.map((f) => (
                    <tr key={`${f.repo}#${f.workflow}#${f.detector}#${f.target}`}>
                      <td>
                        <span className="dt-name">
                          <SeverityBadge severity={f.severity} />
                          <span className="insights-title" title={`${f.title} (${f.target})`}>
                            {f.title}
                          </span>
                        </span>
                      </td>
                      <td className="mono dt-owner insights-repo" title={`${f.repo} · ${f.workflow}`}>
                        {f.repo}
                      </td>
                      <td className="mono muted" title={`${f.trend}, last ${relative(f.last_seen, now)}`}>
                        {f.count}× in {f.runs} {f.runs === 1 ? 'run' : 'runs'} · {f.trend}
                      </td>
                      <td className="mono">
                        <a
                          href={href({
                            name: 'run',
                            repo: f.worst.repo,
                            id: f.worst.run_id,
                            attempt: f.worst.attempt,
                          })}
                        >
                          #{f.worst.run_id}
                        </a>
                      </td>
                      <td className="col-num mono">{saves(f.saving_s || null, f.saving_usd || null)}</td>
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Cell>
  )
}
