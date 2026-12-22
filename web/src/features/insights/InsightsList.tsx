import { useState } from 'react'
import { duration, plural } from '../../lib/format'
import { useScopeRepo } from '../../app/route'
import { Badge, Button, capped, Cell, CopyButton, Meter } from '../../ui'
import { insightsMarkdown, pageBase } from './copy'
import { InsightItem } from './InsightItem'
import { detectorNames, type FindingsCoverage, type Insight } from './types'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const SHOWN = 8

const rows = (list: Insight[]): unknown[] =>
  list.map((i) => ({
    detector: i.detector,
    repo: i.repo,
    workflows: i.workflows,
    severity: i.severity,
    confidence: i.confidence,
    count: i.count,
    runs: i.runs,
    saving_s: i.savingS,
    saving_usd: i.savingUsd,
    per_week_s: i.perWeekS,
    per_week_usd: i.perWeekUsd,
    basis_days: i.basisDays,
    trend: i.trend,
    worst_run: i.worst.run_id,
  }))

/** Ranks findings by impact and distinguishes pending analysis from completed coverage. */
export function InsightsList({ list, coverage }: { list: Insight[]; coverage: FindingsCoverage }) {
  const top = list.find((i) => i.impactS > 0)
  const repo = useScopeRepo() ?? ''
  const [all, setAll] = useState(false)
  const { rows: shown, hidden } = capped(list, all ? list.length : SHOWN)
  return (
    <Cell
      id="insights-findings"
      body="list"
      size="flow"
      reason="A ranked list read from the top, with the tests of the repository below it"
      title="Insights by impact"
      info="Findings of the analysed runs in the selected range. The same finding in several workflows is one insight. They are ranked by the time they cost per week, or by the time seen in the range when less than a day was observed. Savings of different insights can overlap, so they are not added up."
      meta={plural(list.length, 'insight', 'insights')}
      actions={
        <CopyButton
          text={() => insightsMarkdown(list, { base: pageBase(), repo, runs: coverage.runs_analysed })}
          subject="all insights for AI"
          label="Copy all for AI"
          className="ins-copy"
          disabled={list.length === 0}
        />
      }
      data={rows(list)}
    >
      {list.length === 0 && coverage.pending > 0 ? (
        <div className="ins-scan" role="status">
          <Badge tone="neutral">Analysis in progress</Badge>
          <Meter
            value={
              coverage.runs_considered > 0 ? (100 * coverage.runs_analysed) / coverage.runs_considered : 0
            }
            label="Run analysis progress"
            indeterminate={coverage.runs_considered === 0}
          />
          <p className="muted">
            {plural(coverage.runs_analysed, 'run')} analysed; {plural(coverage.pending, 'run')} still loading.
          </p>
        </div>
      ) : list.length === 0 ? (
        <GuidedEmpty
          title={coverage.runs_analysed > 0 ? 'No findings in analysed runs' : 'No analysis available'}
          why={`${plural(coverage.runs_analysed, 'run')} analysed out of ${coverage.runs_considered} considered.${coverage.runs_failed > 0 ? ` ${plural(coverage.runs_failed, 'run')} could not be analysed.` : ''}`}
          action={docsAction('DIAGNOSIS.md', 'Read what the detectors check')}
        />
      ) : (
        <>
          <p className="ins-lead">
            From {plural(coverage.runs_analysed, 'analysed run', 'analysed runs')}
            {top ? (
              <>
                . The biggest is <b>{(detectorNames[top.detector] ?? top.detector).toLowerCase()}</b>, about{' '}
                <b>{duration(top.impactS)}</b> {top.perWeekS === null ? 'in the range' : 'a week'}.
              </>
            ) : (
              '.'
            )}
            {coverage.truncated
              ? ' Only the newest runs with findings were analysed; older ones are not counted.'
              : ''}
            {coverage.pending > 0
              ? ` ${plural(coverage.pending, 'run', 'runs')} still loading; the list grows as they arrive.`
              : ''}
            {coverage.runs_failed > 0
              ? ` ${plural(coverage.runs_failed, 'run', 'runs')} could not be analysed.`
              : ''}
          </p>
          <ol className="ins-list">
            {shown.map((i) => (
              <InsightItem key={i.key} i={i} />
            ))}
          </ol>
          {hidden > 0 ? (
            <p className="ins-more">
              <Button onClick={() => setAll(true)}>Show {hidden} more</Button>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
