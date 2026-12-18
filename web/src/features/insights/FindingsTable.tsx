import { Fragment } from 'react'
import { href } from '../../app/route'
import { duration, usd } from '../../lib/format'
import { Cell, Empty, SeverityBadge } from '../../ui'
import { detectorNames, type DetectorGroup } from './types'

const saves = (seconds: number | null, cost: number | null): string =>
  seconds === null && cost === null
    ? '–'
    : [seconds === null ? '' : duration(seconds), cost === null ? '' : usd(cost)].filter(Boolean).join(' · ')

export const FindingsTable = ({ groups, analysed }: { groups: DetectorGroup[]; analysed: number }) => (
  <Cell
    id="insights-findings"
    title="Findings by detector"
    info="Findings of the latest analysed runs, grouped by the detector that raised them and sorted by the time they could save. There is no endpoint for every finding yet, so this covers only the most recent runs that have findings."
    meta={`from the last ${analysed} analysed runs`}
    data={groups.map((g) => ({
      detector: g.detector,
      count: g.count,
      repos: g.repos,
      severity: g.severity,
      saves_s: g.seconds,
      saves_usd: g.usd,
      findings: g.findings.map((f) => ({
        id: f.id,
        title: f.title,
        repo: f.repo,
        run: f.run_id,
        target: f.target,
      })),
    }))}
  >
    {groups.length === 0 ? (
      <Empty title="Nothing to fix">
        The detectors found nothing in the latest runs. They check shard balance, the critical path, duplicate
        work, queue and setup time, cache misses, runner saturation, timeouts, regressions and cost.
      </Empty>
    ) : (
      <div className="dt-wrap">
        <table className="dt insights-table">
          <thead>
            <tr>
              <th scope="col">Finding</th>
              <th scope="col">Repository</th>
              <th scope="col">Run</th>
              <th scope="col" className="col-num">
                Could save
              </th>
            </tr>
          </thead>
          <tbody>
            {groups.map((g) => (
              <Fragment key={g.detector}>
                <tr className="dt-group">
                  <td colSpan={4}>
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
                {g.findings.map((f) => (
                  <tr key={`${f.repo}#${f.run_id}#${f.id}`}>
                    <td>
                      <span className="dt-name">
                        <SeverityBadge severity={f.severity} />
                        <span className="insights-title" title={`${f.title} (${f.target})`}>
                          {f.title}
                        </span>
                      </span>
                    </td>
                    <td className="mono dt-owner insights-repo" title={f.repo}>
                      {f.repo}
                    </td>
                    <td className="mono">
                      <a
                        href={href({
                          name: 'run',
                          repo: f.repo,
                          id: f.run_id,
                          attempt: f.attempt,
                          ...(f.job_id === undefined ? {} : { job: f.job_id }),
                        })}
                      >
                        #{f.run_id}
                      </a>
                    </td>
                    <td className="col-num mono">{saves(f.savings.seconds, f.savings.usd)}</td>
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
