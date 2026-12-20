import { href } from '../../app/route'
import { duration } from '../../lib/format'
import { Badge, Card, ClipLink, Icon, RollupBar, Skeleton, StatusIcon, type IconName } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { focusIndex, kindLabel } from '../diagnosis/derive'
import { useDiagnosisQuery } from '../diagnosis/api'
import { failingChecks, rollupParts, rollupSummary } from './derive'
import type { Condition, ConditionState, Verdict, VerdictKind } from './verdict'
import type { Check, PrDetail } from './types'
import '../diagnosis/diagnosis.css'

const verdictIcon: Record<VerdictKind, IconName> = {
  ready: 'check',
  blocked: 'x',
  waiting: 'clock',
  attention: 'alert',
  draft: 'pr',
  merged: 'merge',
  closed: 'x-circle',
}

const stateIcon: Record<ConditionState, IconName> = {
  ok: 'check',
  fail: 'x',
  warn: 'alert',
  wait: 'clock',
  none: 'slash',
}

const stateTone: Record<ConditionState, string> = {
  ok: 'ok',
  fail: 'danger',
  warn: 'warn',
  wait: 'info',
  none: 'neutral',
}

const SHOWN = 4
const EXCERPT_LINES = 6

const ConditionRow = ({ c, detail }: { c: Condition; detail: PrDetail }) => (
  <li className={`pr-cond tone-${stateTone[c.state]}`}>
    <Icon name={stateIcon[c.state]} size={16} label={c.state === 'ok' ? 'passing' : c.state} />
    <span className="pr-cond-label">{c.label}</span>
    <span className="pr-cond-text">{c.text}</span>
    {c.key === 'checks' && detail.pr.checks.total > 0 ? (
      <span className="pr-cond-bar">
        <RollupBar segments={rollupParts(detail.pr.checks)} label={rollupSummary(detail.pr.checks)} />
      </span>
    ) : null}
  </li>
)

const Excerpt = ({ check, attempt, repo }: { check: Check; attempt: number; repo: string }) => {
  const runId = check.run_id
  const { data, isLoading } = useDiagnosisQuery(
    { repo, id: runId ?? 0, attempt },
    { skip: runId === undefined || check.job_id === undefined },
  )
  const failure = data?.failures?.find(
    (f) => f.job_id === check.job_id || (check.job_id !== undefined && f.job_ids?.includes(check.job_id)),
  )
  if (runId !== undefined && isLoading)
    return (
      <div className="pr-fail-body">
        <Skeleton lines={3} />
      </div>
    )
  if (!failure)
    return (
      <div className="pr-fail-body is-quiet">
        <p className="muted">
          {runId === undefined
            ? 'This check runs outside GitHub Actions; its details are on the provider.'
            : 'No diagnosis for this job yet. Its log shows the failing step.'}
        </p>
      </div>
    )
  const all = failure.excerpt ?? []
  const at = focusIndex(failure, all)
  const from =
    at < 0
      ? Math.max(0, all.length - EXCERPT_LINES)
      : Math.max(0, Math.min(at - 2, all.length - EXCERPT_LINES))
  const lines = all.slice(from, from + EXCERPT_LINES)
  const focus = at < 0 ? -1 : at - from
  return (
    <div className="pr-fail-body">
      <p className="pr-fail-cause">
        <span className="mono muted">{kindLabel[failure.kind]}</span>
        <ClipText className="pr-fail-title" tabbable={false}>
          {failure.title}
        </ClipText>
      </p>
      {lines.length > 0 ? (
        <pre className="excerpt pr-excerpt" tabIndex={0} aria-label={`Output excerpt of ${check.name}`}>
          {lines.map((l, i) => (
            <code key={`${i}-${l}`} className={i === focus ? 'ex-line is-focus' : 'ex-line'}>
              {l || ' '}
            </code>
          ))}
        </pre>
      ) : (
        <p className="muted">{failure.message}</p>
      )}
    </div>
  )
}

const FailingCheck = ({ check, detail }: { check: Check; detail: PrDetail }) => {
  const attempt = detail.runs.find((r) => r.id === check.run_id)?.attempt ?? 0
  const to =
    check.run_id === undefined
      ? null
      : href({
          name: 'run',
          repo: detail.pr.repo,
          id: check.run_id,
          attempt,
          tab: 'failures',
          ...(check.job_id === undefined ? {} : { job: check.job_id }),
        })
  return (
    <li className="pr-fail">
      <div className="pr-fail-head">
        <StatusIcon status={check.status} conclusion={check.conclusion} />
        {to ? (
          <ClipLink className="pr-fail-name" to={to} tip={`Open ${check.name} in its run's failures`}>
            {check.name}
          </ClipLink>
        ) : (
          <ClipText className="pr-fail-name">{check.name}</ClipText>
        )}
        {check.required ? <Badge tone="danger">required</Badge> : null}
        <span className="pr-fail-time mono muted">
          {check.duration_s > 0 ? duration(check.duration_s) : '–'}
        </span>
      </div>
      <Excerpt check={check} attempt={attempt} repo={detail.pr.repo} />
    </li>
  )
}

/** The merge box of a pull request: the verdict, its three conditions and, when checks fail, each failing check with the excerpt of its diagnosis. */
export const PrVerdict = ({ verdict, detail }: { verdict: Verdict; detail: PrDetail }) => {
  const failing = verdict.kind === 'merged' || verdict.kind === 'closed' ? [] : failingChecks(detail)
  const shown = failing.slice(0, SHOWN)
  return (
    <Card as="article" className={`pr-verdict tone-${verdict.tone}`} aria-label="Merge status">
      <div className="pr-verdict-top">
        <div className="pr-verdict-head">
          <span className="pr-verdict-mark" aria-hidden>
            <Icon name={verdictIcon[verdict.kind]} size={20} />
          </span>
          <div className="pr-verdict-text">
            <h2 className="pr-verdict-title">{verdict.title}</h2>
            <p className="pr-verdict-summary">{verdict.summary}</p>
          </div>
        </div>
        <ul className="pr-conds" aria-label="Merge conditions">
          {verdict.conditions.map((c) => (
            <ConditionRow key={c.key} c={c} detail={detail} />
          ))}
        </ul>
      </div>
      {shown.length > 0 ? (
        <section className="pr-fails" aria-label="Failing checks">
          <ul className="pr-fail-list fill-grid">
            {shown.map((c) => (
              <FailingCheck key={c.id} check={c} detail={detail} />
            ))}
          </ul>
          {failing.length > shown.length ? (
            <p className="pr-fails-more muted">
              {failing.length - shown.length} more failing {failing.length - shown.length === 1 ? 'check' : 'checks'}{' '}
              in the workflows below.
            </p>
          ) : null}
        </section>
      ) : null}
    </Card>
  )
}

/** The merge box while the pull request loads, in the same frame as the loaded one. */
export const PrVerdictSkeleton = () => (
  <Card as="article" className="pr-verdict" aria-label="Merge status">
    <div className="pr-verdict-top">
      <div className="pr-verdict-head">
        <span className="pr-verdict-mark" aria-hidden />
        <div className="pr-verdict-text">
          <Skeleton lines={2} />
        </div>
      </div>
      <div className="pr-conds">
        <Skeleton lines={3} />
      </div>
    </div>
  </Card>
)
