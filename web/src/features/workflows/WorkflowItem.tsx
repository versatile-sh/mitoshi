import { href } from '../../app/route'
import { duration, pct, plural, relative } from '../../lib/format'
import { Badge, RouteLink, StatusIcon, statusLook, Tip } from '../../ui'
import type { WorkflowRow } from './derive'
import { TriggerChips } from './TriggerChips'
import { useTriggers } from './useTriggers'

const rateTone = (rate: number | null): 'ok' | 'warn' | 'danger' | 'neutral' =>
  rate === null ? 'neutral' : rate >= 95 ? 'ok' : rate >= 80 ? 'warn' : 'danger'

/** One workflow in the list: its last run, its numbers over the range and its triggers. The row selects the workflow in the URL. */
export const WorkflowItem = ({
  repo,
  row,
  selected,
  now,
  readTriggers,
}: {
  repo: string
  row: WorkflowRow
  selected: boolean
  now: number
  readTriggers: boolean
}) => {
  const { triggers, known, loading } = useTriggers(row.last, readTriggers && !row.disabled)
  const last = row.last
  return (
    <li className="wf-item">
      <RouteLink
        className="wf-pick row-link"
        to={href({ name: 'repo', repo, tab: 'workflows', workflow: row.key })}
        current={selected}
      >
        <span className="wf-head">
          <span className="wf-name">{row.name}</span>
          {row.disabled ? (
            <Badge tone="warn" title={`GitHub reports this workflow as ${row.state.replaceAll('_', ' ')}`}>
              disabled
            </Badge>
          ) : null}
        </span>
        {row.path ? <span className="wf-path mono muted">{row.path}</span> : null}
        <span className="wf-nums">
          {row.passRate === null ? (
            <span className="muted">{row.total === 0 ? 'no run in range' : 'no finished run'}</span>
          ) : (
            <>
              <Tip tip="Passed runs out of the finished ones in the selected range; cancelled and skipped runs are left out.">
                <span className={`wf-rate tone-${rateTone(row.passRate)}`}>{pct(row.passRate)}</span>
              </Tip>
              <span className="muted">passed</span>
            </>
          )}
          {row.medianS !== null ? (
            <>
              <span className="wf-dot" aria-hidden="true">
                ·
              </span>
              <span className="mono">{duration(row.medianS)}</span>
              <span className="muted">median</span>
            </>
          ) : null}
          <span className="wf-dot" aria-hidden="true">
            ·
          </span>
          <span className="muted">{plural(row.total, 'run')}</span>
        </span>
        <span className="wf-trig">
          {known ? (
            <TriggerChips triggers={triggers} now={now} />
          ) : loading ? (
            <span className="wf-chips-skeleton" aria-hidden="true" />
          ) : null}
        </span>
      </RouteLink>
      {last ? (
        <RouteLink
          className="wf-last"
          to={href({ name: 'run', repo: last.repo, id: last.id, attempt: last.attempt })}
          aria-label={`Open the last run of ${row.name}, ${statusLook(last.status, last.conclusion).label}`}
        >
          <StatusIcon status={last.status} conclusion={last.conclusion} />
          <span>{statusLook(last.status, last.conclusion).label}</span>
          <span className="muted">{relative(last.created_at, now)}</span>
          <span className="mono muted">{last.number ? `#${last.number}` : `#${last.id}`}</span>
        </RouteLink>
      ) : (
        <span className="wf-last muted">Never ran</span>
      )}
    </li>
  )
}
