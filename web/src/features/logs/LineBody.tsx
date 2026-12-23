import { useState, type ReactNode } from 'react'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Button, ClipLink, CodeBlock, RelativeTime, RouteLink } from '../../ui'
import { Fact } from '../fleet/Fact'
import { formatCount, readable, runOf } from './derive'
import { jobsOf, type Repeat } from './repeats'
import type { LogLine } from './types'

const JOBS = 8

const Opened = ({ line, children }: { line: LogLine; children: ReactNode }) => (
  <div className="open-row is-log">
    <CodeBlock code={readable(line.text)} label="Log line" />
    <div className="open-side">{children}</div>
  </div>
)

/** The whole text of a line, where it was written and the way to its job. */
export const LineBody = ({ line }: { line: LogLine }) => (
  <Opened line={line}>
    <dl className="open-facts">
      <Fact name="Repository">{line.repo}</Fact>
      <Fact name="Workflow">{line.workflow}</Fact>
      <Fact name="Job">{line.job}</Fact>
      <Fact name="Step">{line.step}</Fact>
    </dl>
    <RouteLink className="open-leave" to={runOf(line)}>
      Open in Jobs
    </RouteLink>
  </Opened>
)

/** The newest of the lines that say the same thing, and the jobs that wrote them. */
export const RepeatBody = ({ r }: { r: Repeat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [most, setMost] = useState(JOBS)
  const jobs = jobsOf(r.lines)
  const older = jobs.length - most
  return (
    <Opened line={r.sample}>
      <div className="open-runs">
        <p>
          {jobs.length === 1 ? 'The job that wrote it' : `The ${formatCount(jobs.length)} jobs that wrote it`}
        </p>
        <ul>
          {jobs.slice(0, most).map((l) => (
            <li key={`${l.repo}/${l.run_id}/${l.job}`}>
              <ClipLink className="row-link" to={runOf(l)} tip={`${l.job} / ${l.step}`}>
                {l.job}
              </ClipLink>
              <span className="muted clip">{nameOf(l.repo)}</span>
              <span className="muted">
                <RelativeTime at={l.t} now={now} />
              </span>
            </li>
          ))}
        </ul>
        {older > 0 ? (
          <Button onClick={() => setMost(most + JOBS)}>
            {`Show ${formatCount(Math.min(older, JOBS))} more`}
          </Button>
        ) : null}
      </div>
    </Opened>
  )
}
