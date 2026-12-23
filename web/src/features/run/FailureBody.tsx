import { runHref } from '../../app/route'
import type { JobView } from '../../model/types'
import { Badge, Picker, RouteLink, Tip } from '../../ui'
import { plural } from '../../lib/format'
import { jobNames, jobsOf, kindOfFailure, messageOf, stepOf } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import { Said } from '../fleet/Said'
import { FailureRow } from './FailureRow'
import { isNews } from './insight'
import './findings.css'

const nextStep = (hint: string): string => hint.replace(/\bthe excerpt\b/g, 'the lines below')

const placeOf = (f: Failure): string => (f.file ? `${f.file}${f.line ? `:${f.line}` : ''}` : '')

type EarlierProps = { f: Failure; first: Failure; more: number; jobs: readonly JobView[]; to: string }

const Earlier = ({ f, first, more, jobs, to }: EarlierProps) => {
  const own = jobsOf(first).some((id) => jobsOf(f).includes(id))
  return (
    <p className="failure-first">
      <b>Start with</b>{' '}
      <RouteLink className="goes" to={to}>
        {first.title}
      </RouteLink>
      {more > 0 ? ` and ${plural(more, 'more failure')}` : ''}:{' '}
      {own
        ? 'that step had failed before this one ran.'
        : `${jobNames(first, jobs)} had failed before this job ran, and this job needs it.`}
    </p>
  )
}

export type FailureBodyProps = {
  f: Failure
  list: readonly Failure[]
  jobs: readonly JobView[]
  repo: string
  shown: number
  below: readonly string[]
  hrefOf: (f: Failure) => string
  onOpen: (f: Failure) => void
  onJob: (job: number) => void
}

/** What a failure says, once each: its kind and place, what happened unless a log line `below` says it, and what to do. One that came after others leads to the first of them; a gate names those behind it instead. */
export const FailureBody = ({
  f,
  list,
  jobs,
  repo,
  shown,
  below,
  hrefOf,
  onOpen,
  onJob,
}: FailureBodyProps) => {
  const ids = jobsOf(f)
  const nameOf = (id: number): string => jobs.find((j) => j.id === id)?.name ?? `job ${id}`
  const causes = list.filter((x) => f.upstream?.includes(x.id))
  const [first] = causes
  const kind = kindOfFailure(f)
  const step = stepOf(f, jobs)
  const place = placeOf(f)
  const message = messageOf(f, below)
  return (
    <div className="finding failure">
      <div className="finding-facts">
        {kind ? <b>{kind}</b> : null}
        {ids.length > 1 ? (
          <Picker
            label="Show the log of another job with this failure"
            trigger={<span className="failure-job">{nameOf(shown)}</span>}
            options={ids.map((id) => ({ value: String(id), text: nameOf(id) }))}
            value={String(shown)}
            onSelect={(id) => onJob(Number(id))}
          />
        ) : (
          <span className="finding-where">{nameOf(f.job_id)}</span>
        )}
        {ids.length > 1 ? <span>the same in {ids.length} jobs</span> : null}
        {step ? <span>{step}</span> : null}
        {place ? <span className="mono">{place}</span> : null}
        {f.test && !f.title.includes(f.test) ? <span className="mono">{f.test}</span> : null}
        {f.flaky ? (
          <Tip tip="It failed here and passed on a retry or in another run of the same commit, so the cause may not be the change">
            <Badge tone="warn">Flaky</Badge>
          </Tip>
        ) : null}
        {f.first_seen_run ? (
          <RouteLink className="goes" to={runHref({ repo, id: f.first_seen_run, attempt: 0 })}>
            First seen in run {f.first_seen_run}
          </RouteLink>
        ) : null}
      </div>
      {first && f.kind !== 'gate' ? (
        <Earlier f={f} first={first} more={causes.length - 1} jobs={jobs} to={hrefOf(first)} />
      ) : null}
      {first && f.kind === 'gate' ? (
        <section className="failure-causes" aria-label="Fix these first">
          <p>
            This job only reports the result of the jobs it waits for. It turns green when{' '}
            {causes.length === 1 ? 'this failure is' : 'these failures are'} fixed:
          </p>
          <ul className="finding-list">
            {causes.map((c) => (
              <FailureRow key={c.id} f={c} jobs={jobs} onOpen={onOpen} />
            ))}
          </ul>
        </section>
      ) : (
        <div className="failure-said">
          {message && isNews(message, f.title) ? <p>{message}</p> : null}
          {f.hint ? (
            <p>
              <b>What to do:</b> <Said text={nextStep(f.hint)} />
            </p>
          ) : null}
        </div>
      )}
    </div>
  )
}
