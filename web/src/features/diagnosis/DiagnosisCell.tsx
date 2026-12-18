import { poll } from '../../api/api'
import { useDiagnosisQuery } from './api'
import { runHref } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { JobView, RunView, Mode } from '../../model/types'
import { Cell, ErrorState, Icon, Skeleton, RouteLink } from '../../ui'
import { deliveryLabel, groupFailures } from './derive'
import { FailureCard } from './FailureCard'
import './diagnosis.css'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const failedRun = (view: RunView): boolean =>
  view.run.conclusion === 'failure' ||
  view.run.conclusion === 'timed_out' ||
  (view.jobs ?? []).some((j: JobView) => j.conclusion === 'failure' || j.conclusion === 'timed_out')

export const DiagnosisCell = ({ view, mode }: { view: RunView; mode: Mode }) => {
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const { data, isLoading, error } = useDiagnosisQuery(key, {
    ...poll(view.run.status === 'completed' || mode === 'demo' ? 0 : 15000),
  })
  const now = useNow()
  const failed = failedRun(view)
  const failures = data?.failures ?? []
  const delivery = data?.delivery ?? []
  const done = view.run.status === 'completed'

  if (isLoading)
    return failed ? (
      <Cell id="why" span="full" title="Why it failed">
        <Skeleton lines={4} />
      </Cell>
    ) : null
  if (error)
    return failed ? (
      <Cell id="why" span="full" title="Why it failed">
        <ErrorState error={error} />
      </Cell>
    ) : null
  if (!failed && failures.length === 0 && delivery.length === 0 && !done) return null

  const groups = groupFailures(failures, view.jobs ?? [])
  const jobNames = new Map((view.jobs ?? []).map((j) => [j.id, j.name]))
  const titles = new Map(failures.map((f) => [f.id, f.title]))
  const meta = failures.length
    ? `${failures.length} ${failures.length === 1 ? 'failure' : 'failures'} in ${groups.length} ${groups.length === 1 ? 'job' : 'jobs'}`
    : undefined

  return (
    <Cell id="why" span="full" title="Why it failed" meta={meta}>
      {delivery.length ? (
        <ul className="delivery-strip" aria-label="Delivery issues">
          {delivery.map((d) => (
            <li key={`${d.kind}-${d.at}-${d.delivery_id ?? ''}`} className="delivery-item">
              <Icon name="alert" size={16} className="delivery-icon" />
              <span className="delivery-label">{deliveryLabel[d.kind]}</span>
              <span className="delivery-detail">{d.detail}</span>
              {d.delivery_id ? <span className="mono muted">#{d.delivery_id}</span> : null}
              <span className="muted delivery-at">{relative(d.at, now)}</span>
            </li>
          ))}
        </ul>
      ) : null}
      {groups.length ? (
        <div className="fail-groups">
          {groups.map((g) => (
            <section key={g.jobId} className="fail-group" aria-label={g.jobName}>
              <h3 className="fail-group-head">
                <RouteLink to={runHref(key, { job: g.jobId })}>{g.jobName}</RouteLink>
                <span className="muted mono">{g.failures.length}</span>
              </h3>
              <ol className="fail-list">
                {g.failures.map((f) => (
                  <FailureCard key={f.id} failure={f} run={key} jobNames={jobNames} titles={titles} />
                ))}
              </ol>
            </section>
          ))}
        </div>
      ) : delivery.length === 0 ? (
        <GuidedEmpty
          title={failed ? 'No cause found in the logs' : 'Nothing failed in this run'}
          why={
            failed
              ? 'The run failed but no known failure pattern matched.'
              : 'No failing step, no flaky retry and no delivery problem were found.'
          }
          action={
            failed
              ? { kind: 'link', href: runHref(key, { tab: 'jobs' }), label: 'Open the job logs' }
              : docsAction('DIAGNOSIS.md', 'Read what is checked')
          }
        />
      ) : null}
    </Cell>
  )
}
