import { href, runHref } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { Badge, Button, Icon, LinkButton, Tip, type IconName, type Tone } from '../../ui'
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

export const FailureCard = ({ failure: f, run }: { failure: Failure; run: Run }) => {
  const [copied, copy] = useClipboard()
  const excerpt = f.excerpt ?? []
  const focus = focusIndex(f, excerpt)
  const where = locator(f)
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
        {f.count && f.count > 1 ? <span className="mono muted">in {f.count} jobs</span> : null}
        {f.flaky ? (
          <Tip tip="It failed here and passed on a re-run or in other runs of the same commit, so the cause may not be the change">
            <Badge tone="warn">flaky</Badge>
          </Tip>
        ) : null}
        {f.first_seen_run ? (
          <a
            className="fail-seen mono"
            href={runHref({ repo: run.repo, id: f.first_seen_run, attempt: 0 })}
            title="Earliest run where the same failure appeared"
          >
            first seen in run #{f.first_seen_run}
          </a>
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
      {f.upstream?.length ? (
        <p className="fail-upstream">
          <span className="fail-hint-label">Caused by</span>{' '}
          {f.upstream.map((u, i) => (
            <span key={u}>
              {i ? ', ' : ''}
              <a
                className="mono"
                href={href({ name: 'run', ...run })}
                onClick={(e) => {
                  e.preventDefault()
                  document.getElementById(`fail-${u}`)?.scrollIntoView({ block: 'center' })
                }}
              >
                {u}
              </a>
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
        <LinkButton href={logHref} icon="search">
          {f.log_line ? `Open in log, line ${f.log_line}` : 'Open job log'}
        </LinkButton>
        <Button
          variant="ghost"
          icon={copied ? 'check' : 'copy'}
          onClick={() => void copy(failureMarkdown(f))}
          aria-live="polite"
        >
          {copied ? 'Copied' : 'Copy for AI'}
        </Button>
      </div>
    </li>
  )
}
