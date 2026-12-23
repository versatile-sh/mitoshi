import { useState } from 'react'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { href, runHref } from '../../app/route'
import { approx, usd } from '../../lib/format'
import { useMedia } from '../../lib/media'
import type { Finding, RunView, Severity } from '../../model/types'
import { Cell, CopyButton, Empty, Icon, RouteLink, SeverityBadge, Tooltip } from '../../ui'
import { inRun } from '../context/target'
import { findingMarkdown, findingsMarkdown } from '../insights/copy'
import { happenedOf } from '../insights/explain'
import { detectorNames } from '../insights/types'
import { Detail, STACKED } from './Detail'
import { FindingBody } from './FindingBody'
import { byImpact, findingTitle, gapsOf, placeOf, plainTitle, savingShort, sentence } from './insight'
import { SAMPLER_DOCS } from './RunStats'
import { withFinding, type RunRoute } from './tabs'
import './findings.css'

/** The findings of a run, the worst first. */
export const rankInsights = (view: RunView): Finding[] => (view.analysis.findings ?? []).toSorted(byImpact)

/** One line per finding for a dashboard panel: severity, the title cut to one line, the saving; the full text opens in the tooltip and the row opens the Insights tab. */
export const InsightBrief = ({ list, to }: { list: Finding[]; to: (f: Finding) => string }) => (
  <div className="brief">
    <div className="brief-head" aria-hidden>
      <span>Severity</span>
      <span>Finding</span>
      <span>Saving</span>
    </div>
    <ul className="brief-list">
      {list.map((f) => {
        const title = plainTitle(f)
        const saving = savingShort(f)
        return (
          <li key={f.id} className="brief-row">
            <SeverityBadge severity={f.severity} />
            <Tooltip title={title} description={happenedOf(f)}>
              {(bind) => (
                <RouteLink to={to(f)} {...bind} className="brief-title row-link clip">
                  {title}
                </RouteLink>
              )}
            </Tooltip>
            {saving ? <span className="brief-save mono">{saving}</span> : null}
          </li>
        )
      })}
    </ul>
  </div>
)

const contextOf = (f: Finding, run: string): string =>
  f.job_id ? inRun({ job: f.job_id, step: f.step }) : run

type FindingRowProps = { f: Finding; run: string; open: boolean; onOpen: (id: string) => void }

const FindingRow = ({ f, run, open, onOpen }: FindingRowProps) => {
  const place = placeOf(f)
  const saving = savingShort(f)
  return (
    <li>
      <button
        type="button"
        className={open ? 'finding-row is-selected' : 'finding-row'}
        aria-current={open ? 'true' : undefined}
        data-context={contextOf(f, run)}
        onClick={() => onOpen(f.id)}
      >
        <span className="finding-name">
          <span className="finding-title">{findingTitle(f)}</span>
          <span className="finding-place">{place}</span>
        </span>
        {saving ? <span className="finding-save">{saving}</span> : null}
      </button>
    </li>
  )
}

type Level = { severity: Severity; list: Finding[] }

const SEVERITIES: readonly Severity[] = ['critical', 'high', 'medium', 'low', 'info']

const levelsOf = (ranked: readonly Finding[]): Level[] =>
  SEVERITIES.map((severity) => ({ severity, list: ranked.filter((f) => f.severity === severity) })).filter(
    (l) => l.list.length > 0,
  )

const named = (check: string): string =>
  /^[A-Z][a-z]/.test(check) ? check.charAt(0).toLowerCase() + check.slice(1) : check

/** The checks that had nothing to judge, so that a short list is not read as a clean one. */
export const NotChecked = ({ view }: { view: RunView }) => {
  const gaps = gapsOf(view.analysis.coverage?.skipped ?? [], detectorNames)
  if (gaps.length === 0) return null
  return (
    <p className="finding-gaps">
      Not checked: {gaps.map((g) => `${g.checks.map(named).join(', ')} (${g.reason})`).join('; ')}.
      {view.has_samples ? null : (
        <>
          {' '}
          <a href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
            How to record runner samples <Icon name="external" size={12} />
          </a>
        </>
      )}
    </p>
  )
}

const gainOf = ({ saved_s, saved_usd }: RunView['analysis']['totals']): string | undefined => {
  if (saved_s) return `saves ~${approx(saved_s)} per run`
  return saved_usd ? `saves ~${usd(saved_usd)} per run` : undefined
}

/** The findings of a run, the worst first, with the open one beside them. */
export const Insights = ({ view, route }: { view: RunView; route: RunRoute }) => {
  const list = rankInsights(view)
  const { run } = view
  const running = run.status !== 'completed'
  const [first] = useState(list[0]?.id)
  const stacked = useMedia(STACKED)
  const picked = list.find((f) => f.id === route.open?.[0])
  const open = picked ?? list.find((f) => f.id === first) ?? list[0]
  const gain = gainOf(view.analysis.totals)
  const logLine = open?.evidence?.['log_line']?.v
  if (!open)
    return (
      <div className="pane fill-host">
        <Cell size="fill" title="Insights">
          <Empty title={running ? 'Nothing found so far' : 'Nothing to fix'}>
            {running
              ? 'The checks run again each time a job ends.'
              : 'Every check that had its data found nothing.'}
          </Empty>
          <NotChecked view={view} />
        </Cell>
      </div>
    )
  return (
    <div className="panel-frame pane-insights">
      <Cell
        id="findings"
        size="fill"
        title="Insights"
        meta={gain}
        menu={{
          data: list,
          ai: findingsMarkdown(list, run, { runs: 1 }, view.analysis.totals.saved_s ?? 0),
        }}
      >
        {levelsOf(list).map((level) => (
          <section key={level.severity} aria-label={`Severity: ${level.severity}`}>
            <h3 className={`finding-group is-${level.severity}`}>{sentence(level.severity)}</h3>
            <ul className="finding-list">
              {level.list.map((f) => (
                <FindingRow
                  key={f.id}
                  f={f}
                  run={runHref(route)}
                  open={f === (stacked ? picked : open)}
                  onOpen={(id) => go(href(withFinding(route, id)))}
                />
              ))}
            </ul>
          </section>
        ))}
        <NotChecked view={view} />
      </Cell>
      <Detail
        key={open.id}
        id="finding"
        title={findingTitle(open)}
        data={open}
        picked={picked !== undefined}
        onClose={() => replacePlace(href(withFinding(route)))}
        actions={
          <>
            {open.job_id ? (
              <RouteLink
                className="goes"
                to={runHref(route, {
                  tab: 'jobs',
                  job: open.job_id,
                  ...(open.step ? { step: open.step } : {}),
                  ...(logLine ? { line: logLine } : {}),
                })}
              >
                Open in Jobs
              </RouteLink>
            ) : null}
            <CopyButton
              text={() => findingMarkdown(open, run)}
              subject="this insight for AI"
              label="Copy for AI"
            />
          </>
        }
      >
        <FindingBody f={open} repo={run.repo} />
      </Detail>
    </div>
  )
}
