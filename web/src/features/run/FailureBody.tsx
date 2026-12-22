import { runHref } from '../../app/route'
import type { JobView } from '../../model/types'
import { Badge, Picker, RouteLink, Tip } from '../../ui'
import { jobsOf, kindOfFailure, stepOf } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import { Said } from '../failures/FailureLog'
import { FailureRow } from './FailureRow'
import { isNews } from './insight'
import './findings.css'

const nextStep = (hint: string): string => hint.replace(/\bthe excerpt\b/g, 'the lines below')

const placeOf = (f: Failure): string => (f.file ? `${f.file}${f.line ? `:${f.line}` : ''}` : '')

export type FailureBodyProps = {
  f: Failure
  list: readonly Failure[]
  jobs: readonly JobView[]
  repo: string
  shown: number
  onOpen: (f: Failure) => void
  onJob: (job: number) => void
}

/** What a failure says, once each: its kind and place, what happened and what to do. A gate names the failures behind it instead, and each opens in place. */
export const FailureBody = ({ f, list, jobs, repo, shown, onOpen, onJob }: FailureBodyProps) => {
  const ids = jobsOf(f)
  const nameOf = (id: number): string => jobs.find((j) => j.id === id)?.name ?? `job ${id}`
  const causes = list.filter((x) => f.upstream?.includes(x.id))
  const kind = kindOfFailure(f)
  const step = stepOf(f, jobs)
  const place = placeOf(f)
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
            <Badge tone="warn">flaky</Badge>
          </Tip>
        ) : null}
        {f.first_seen_run ? (
          <RouteLink className="goes" to={runHref({ repo, id: f.first_seen_run, attempt: 0 })}>
            First seen in run {f.first_seen_run}
          </RouteLink>
        ) : null}
      </div>
      {causes.length > 0 ? (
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
          {f.message && isNews(f.message, f.title) ? <p>{f.message}</p> : null}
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
