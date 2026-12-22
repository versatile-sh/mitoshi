import { useState } from 'react'
import { useRunTestsQuery, type RunKey } from '../../api/api'
import { duration, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Button, Empty, Meter, Segmented, Skeleton } from '../../ui'
import {
  isLive,
  liveElapsed,
  PAGE,
  rowsOf,
  shortPkg,
  sortFinished,
  summarize,
  type FinishedSort,
} from './derive'
import { StackCommands } from '../onboarding/StackCommands'
import type { JobTests, TestResult } from './types'
import './live.css'

const secs = (s: number): string => (s >= 10 ? duration(s) : `${s.toFixed(s < 1 ? 2 : 1)}s`)

const nameOf = (r: TestResult): string => r.name || r.pkg

const tookOf = (r: TestResult): string => {
  if (r.from_attempt > 0) return `attempt ${r.from_attempt}`
  return r.name === '' && r.duration_s === 0 ? '–' : secs(r.duration_s)
}

const quiet = ({ suite }: JobTests): string => {
  if (!suite) return 'No test is running right now.'
  if (suite.ended) return 'The suite ended.'
  return suite.together
    ? 'Its runner has not said which spec runs. The results may come together at the end.'
    : 'No spec is running right now.'
}

const Running = ({ job, now }: { job: JobTests; now: number }) => (
  <section className="lt-section" aria-label="Running now">
    <h4 className="lt-head">
      Running now <span className="mono muted">{job.running.length + job.running_more}</span>
    </h4>
    {job.running.length === 0 ? (
      <p className="lt-none muted">{quiet(job)}</p>
    ) : (
      <ul className="lt-list lt-running">
        {job.running.map((t) => (
          <li key={`${t.pkg}\u0000${t.name}`}>
            <span className="lt-name">
              <span className="mono lt-test">{t.name}</span>
              <span className="muted lt-pkg">{shortPkg(t.pkg)}</span>
            </span>
            {t.paused ? <Badge tone="neutral">paused</Badge> : null}
            <span className="mono lt-time">{secs(liveElapsed(t, job.received_at, now))}</span>
          </li>
        ))}
        {job.running_more > 0 ? <li className="muted">+{job.running_more} more running</li> : null}
      </ul>
    )}
  </section>
)

const Row = ({ r }: { r: TestResult }) => {
  const head = (
    <>
      <Badge tone={r.outcome === 'fail' ? 'danger' : r.outcome === 'skip' ? 'neutral' : 'ok'}>
        {r.outcome}
      </Badge>
      <span className="lt-name">
        <span className="mono lt-test">{nameOf(r)}</span>
        {r.name ? <span className="muted lt-pkg">{shortPkg(r.pkg)}</span> : null}
      </span>
      <span className="mono lt-time">{tookOf(r)}</span>
    </>
  )
  if (r.outcome !== 'fail' || r.output.length === 0) return <li>{head}</li>
  return (
    <li className="lt-fail">
      <details>
        <summary>{head}</summary>
        <pre className="lt-output mono">{r.output.join('\n')}</pre>
      </details>
    </li>
  )
}

const Finished = ({ job }: { job: JobTests }) => {
  const [by, setBy] = useState<FinishedSort>(job.failed > 0 ? 'failed' : 'slowest')
  const [shown, setShown] = useState(PAGE)
  const finished = rowsOf(job)
  const rows = sortFinished(finished, by)
  const noun = finished.some((r) => r.name === '') ? 'spec' : 'test'
  return (
    <section className="lt-section" aria-label="Finished tests">
      <div className="lt-bar">
        <h4 className="lt-head">
          Finished <span className="mono muted">{finished.length}</span>
        </h4>
        <Segmented<FinishedSort>
          label="Order finished tests"
          value={by}
          onChange={(v) => {
            setBy(v)
            setShown(PAGE)
          }}
          options={[
            { value: 'slowest', label: 'Slowest' },
            { value: 'recent', label: 'Recent' },
            { value: 'failed', label: 'Failed' },
          ]}
        />
      </div>
      {rows.length === 0 ? (
        <p className="lt-none muted">
          {by === 'failed' ? `No ${noun} has failed.` : 'Nothing has finished yet.'}
        </p>
      ) : (
        <ul className="lt-list lt-finished">
          {rows.slice(0, shown).map((r) => (
            <Row key={`${r.seq}`} r={r} />
          ))}
          {rows.length > shown ? (
            <li className="lt-more">
              <Button variant="ghost" onClick={() => setShown(shown + PAGE)}>
                Show {Math.min(PAGE, rows.length - shown)} more of {rows.length - shown}
              </Button>
            </li>
          ) : null}
        </ul>
      )}
      {job.dropped > 0 ? (
        <p className="lt-none muted">{job.dropped} results were left out to stay inside the size limits.</p>
      ) : null}
    </section>
  )
}

const Panel = ({ job }: { job: JobTests }) => {
  const now = useNow(job.running.length > 0 ? 1000 : null)
  const s = summarize(job)
  const live = isLive(job)
  return (
    <div className="lt">
      <div className="lt-summary">
        <Meter
          value={s.pct}
          label={`${s.done} of ${s.total} ${job.suite ? 'specs' : 'tests'} done`}
          tone={s.failed > 0 ? 'danger' : 'accent'}
        />
        <span className="mono">
          {s.done}
          {s.total > 0 ? `/${s.total}` : ''} {job.suite ? 'specs ' : ''}done
        </span>
        {s.failed > 0 ? (
          <Badge tone="danger">
            {job.suite ? `${plural(s.failed, 'spec')} failed` : `${s.failed} failed`}
          </Badge>
        ) : null}
        {s.skipped > 0 ? <span className="muted">{s.skipped} skipped</span> : null}
      </div>
      {s.slowest ? (
        <p className="lt-slowest muted">
          {live ? 'Slowest so far' : 'Slowest'} <span className="mono">{nameOf(s.slowest)}</span>{' '}
          {tookOf(s.slowest)}
        </p>
      ) : null}
      {live ? <Running job={job} now={now} /> : null}
      <Finished job={job} />
    </div>
  )
}

/** Live per-test panel of one job: what runs now with its own timer, what finished and how long it took, failures with their output. */
export const LiveTests = ({ run, job }: { run: RunKey; job: number }) => {
  const { data, isLoading, isError } = useRunTestsQuery(run)
  const jt = data?.jobs.find((j) => j.job_id === job)
  if (isLoading) return <Skeleton lines={5} />
  if (isError) return <Empty size="inline" title="Per-test data could not be loaded." />
  if (!jt)
    return (
      <Empty size="inline" title="No per-test data for this job.">
        Write the test output of your stack to a file and give it to the sampler with{' '}
        <span className="mono">progress-file</span>.
        <StackCommands mode="sampler" />
      </Empty>
    )
  return <Panel job={jt} />
}

/** How many tests of the job are running, for the tab label; zero when nothing is known. */
export const useRunningCount = (run: RunKey, job: number): number => {
  const { data } = useRunTestsQuery(run)
  const jt = data?.jobs.find((j) => j.job_id === job)
  return jt ? jt.running.length + jt.running_more : 0
}
