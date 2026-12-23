import { Fragment } from 'react'
import { href } from '../../app/route'
import { duration, plural, relative, usd } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import { Cell, RouteLink, SeverityBadge, Table } from '../../ui'
import { detectorNames, type DetectorGroup } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const saves = (seconds: number | null, cost: number | null): string =>
  seconds === null && cost === null
    ? '–'
    : [seconds === null ? '' : duration(seconds), cost === null ? '' : usd(cost)].filter(Boolean).join(' · ')

export const FindingsTable = ({ groups, analysed }: { groups: DetectorGroup[]; analysed: number }) => {
  const now = useNow(RELATIVE_TICK_MS)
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
        <GuidedEmpty
          title="Nothing to fix"
          why="The detectors found nothing in the latest runs."
          action={docsAction('DIAGNOSIS.md', 'Read what the detectors check')}
        />
      ) : (
        <Table className="insights-table">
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
                      <span className="mono muted">{plural(g.count, 'finding')}</span>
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
                      {f.count}× in {plural(f.runs, 'run')} · {f.trend}
                    </td>
                    <td className="mono">
                      <RouteLink
                        className="row-link"
                        to={href({
                          name: 'run',
                          repo: f.worst.repo,
                          id: f.worst.run_id,
                          attempt: f.worst.attempt,
                        })}
                      >
                        {runIdLabel(f.worst.run_id)}
                      </RouteLink>
                    </td>
                    <td className="col-num mono">{saves(f.saving_s || null, f.saving_usd || null)}</td>
                  </tr>
                ))}
              </Fragment>
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}
