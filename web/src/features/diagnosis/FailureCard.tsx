import { scrollBehavior } from '../../lib/motion'
import { runHref } from '../../app/route'
import {
  Badge,
  Button,
  CopyButton,
  Icon,
  LinkButton,
  Tip,
  Tooltip,
  RouteLink,
  type IconName,
  type Tone,
} from '../../ui'
import { failureMarkdown, focusIndex, kindLabel, locator } from './derive'
import type { Failure, FailureKind } from './types'

const kindIcon: Record<FailureKind, IconName> = {
  test: 'flag',
  lint: 'search',
  build: 'cpu',
  timeout: 'clock',
  cancelled: 'slash',
  infra: 'disk',
  dependency: 'download',
  permission: 'alert',
  unknown: 'alert',
  gate: 'flag',
}

const kindTone: Record<FailureKind, Tone> = {
  test: 'danger',
  lint: 'warn',
  build: 'danger',
  timeout: 'warn',
  cancelled: 'neutral',
  infra: 'info',
  dependency: 'warn',
  permission: 'warn',
  unknown: 'neutral',
  gate: 'neutral',
}

type Run = { repo: string; id: number; attempt: number }

type Props = {
  failure: Failure
  run: Run
  jobNames?: ReadonlyMap<number, string>
  titles?: ReadonlyMap<string, string>
}

export const revealLog = (): void => {
  requestAnimationFrame(() =>
    document.getElementById('failure-log')?.scrollIntoView({ block: 'nearest', behavior: scrollBehavior() }),
  )
}

export const FailureCard = ({ failure: f, run, jobNames, titles }: Props) => {
  const excerpt = f.excerpt ?? []
  const focus = focusIndex(f, excerpt)
  const where = locator(f)
  const reachable = !jobNames || jobNames.has(f.job_id)
  const reason = 'This job is not part of the run, so its log cannot be opened'
  const actionLabel = f.log_line ? `Open in log, line ${f.log_line}` : 'Open job log'
  const logHref = runHref(run, {
    tab: 'failures',
    job: f.job_id,
    ...(f.step_number ? { step: f.step_number } : {}),
    ...(f.log_line ? { line: f.log_line } : {}),
  })
  return (
    <li className="fail-card" id={`fail-${f.id}`}>
      <div className="fail-card-head">
        <span className={`fail-kind tone-${kindTone[f.kind]}`}>
          <Icon name={kindIcon[f.kind]} size={14} />
          {kindLabel[f.kind]}
        </span>
        {f.tool ? <span className="mono muted">{f.tool}</span> : null}
        {f.gate ? (
          <Tip tip="This job only reports the result of the jobs it waits for; its own log holds no cause">
            <Badge tone="neutral">gate</Badge>
          </Tip>
        ) : null}
        {f.count && f.count > 1 ? <span className="mono muted">in {f.count} jobs</span> : null}
        {f.flaky ? (
          <Tip tip="It failed here and passed on a re-run or in other runs of the same commit, so the cause may not be the change">
            <Badge tone="warn">flaky</Badge>
          </Tip>
        ) : null}
        {f.quarantined ? (
          <Tip tip="An admin quarantined this test: its failures are listed apart and are not counted as a regression">
            <Badge tone="neutral">quarantined</Badge>
          </Tip>
        ) : null}
        {f.first_seen_run ? (
          <Tooltip title="Earliest run where the same failure appeared">
            {(bind) => (
              <RouteLink
                {...bind}
                className="fail-seen mono"
                to={runHref({ repo: run.repo, id: f.first_seen_run ?? 0, attempt: 0 })}
              >
                first seen in run id {f.first_seen_run}
              </RouteLink>
            )}
          </Tooltip>
        ) : null}
      </div>
      <p className="fail-title">{f.title}</p>
      {where ? <p className="fail-where mono">{where}</p> : null}
      {f.message ? <p className="fail-message">{f.message}</p> : null}
      {excerpt.length ? (
        <pre className="excerpt" tabIndex={0} aria-label="Output excerpt">
          {excerpt.map((l, i) => (
            <code
              key={`${i}-${l}`}
              className={i === focus ? 'ex-line is-focus' : 'ex-line'}
              aria-label={i === focus ? 'Failing line' : undefined}
            >
              {l || ' '}
            </code>
          ))}
        </pre>
      ) : null}
      {f.job_ids && f.job_ids.length > 1 ? (
        <p className="fail-jobs">
          <span className="fail-hint-label">Same failure in</span>{' '}
          {f.job_ids.map((id, i) => (
            <span key={id}>
              {i ? ', ' : ''}
              <RouteLink to={runHref(run, { job: id })}>{jobNames?.get(id) ?? `job ${id}`}</RouteLink>
            </span>
          ))}
        </p>
      ) : null}
      {f.upstream?.length ? (
        <p className="fail-upstream">
          <span className="fail-hint-label">Caused by</span>{' '}
          {f.upstream.map((u, i) => (
            <span key={u}>
              {i ? ', ' : ''}
              <button
                type="button"
                className="route-link"
                onClick={() => document.getElementById(`fail-${u}`)?.scrollIntoView({ block: 'center' })}
              >
                {titles?.get(u) ?? u}
              </button>
            </span>
          ))}
        </p>
      ) : null}
      {f.hint ? (
        <p className="fail-hint">
          <span className="fail-hint-label">Hint</span> {f.hint}
        </p>
      ) : null}
      <div className="fail-actions">
        {reachable ? (
          <LinkButton href={logHref} icon="search" onNavigate={revealLog}>
            {actionLabel}
          </LinkButton>
        ) : (
          <Tip tip={reason}>
            <Button icon="search" disabled aria-describedby={`fail-${f.id}-why`}>
              {actionLabel}
            </Button>
          </Tip>
        )}
        {reachable ? null : (
          <span id={`fail-${f.id}-why`} className="visually-hidden">
            {reason}
          </span>
        )}
        <CopyButton text={() => failureMarkdown(f)} subject="failure for AI" label="Copy for AI" />
      </div>
    </li>
  )
}
