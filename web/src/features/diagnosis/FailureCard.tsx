import { runHref } from '../../app/route'
import { Badge, CopyButton, LinkButton, RouteLink } from '../../ui'
import { Said } from '../fleet/Said'
import { excerptOf, failureMarkdown, jobsOf, kindOfFailure, locator, messageOf } from './derive'
import { Excerpt } from './Excerpt'
import type { Failure } from './types'

type Run = { repo: string; id: number; attempt: number }

/** One failure alone, as an answer in the chat: what failed, where, its log lines and what to do. */
export const FailureCard = ({ failure: f, run }: { failure: Failure; run: Run }) => {
  const kind = kindOfFailure(f)
  const where = locator(f)
  const hit = jobsOf(f).length
  const message = messageOf(f, excerptOf(f).lines)
  return (
    <li className="fail-card">
      <p className="fail-title">{f.title}</p>
      <p className="fail-facts">
        {kind ? <span>{kind}</span> : null}
        {where ? <span className="mono">{where}</span> : null}
        {hit > 1 ? <span>in {hit} jobs</span> : null}
        {f.flaky ? <Badge tone="warn">Flaky</Badge> : null}
        {f.quarantined ? <Badge tone="neutral">quarantined</Badge> : null}
        {f.first_seen_run ? (
          <RouteLink className="goes" to={runHref({ repo: run.repo, id: f.first_seen_run, attempt: 0 })}>
            First seen in run {f.first_seen_run}
          </RouteLink>
        ) : null}
      </p>
      {message && message !== f.title ? <p className="fail-message">{message}</p> : null}
      <Excerpt f={f} />
      {f.hint ? (
        <p className="fail-hint">
          <b>What to do</b> <Said text={f.hint} />
        </p>
      ) : null}
      <div className="fail-actions">
        <LinkButton
          href={runHref(run, {
            tab: 'failures',
            job: f.job_id,
            ...(f.step_number ? { step: f.step_number } : {}),
            ...(f.log_line ? { line: f.log_line } : {}),
          })}
        >
          Open in the run
        </LinkButton>
        <CopyButton text={() => failureMarkdown(f)} subject="this failure for AI" label="Copy for AI" />
      </div>
    </li>
  )
}
