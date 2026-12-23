import { skipToken } from '@reduxjs/toolkit/query'
import { useState } from 'react'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Button, ClipLink, CodeBlock, CopyButton, RelativeTime, RouteLink } from '../../ui'
import { Fact } from '../fleet/Fact'
import { useLinesAroundQuery } from './api'
import { flush, lineAt, nearLines, type NearLine } from './around'
import { formatCount, runOf } from './derive'
import { jobsOf, type Repeat } from './repeats'
import type { LogLine } from './types'

const JOBS = 8

type NearProps = { of: LogLine; lines: NearLine[]; waiting: boolean; inRow: boolean }

const Near = ({ of, lines, waiting, inRow }: NearProps) => (
  <ol
    className={`lg-near${inRow ? ' is-nowrap' : ''}${waiting ? ' is-waiting' : ''}`}
    aria-label="Lines of the log"
    {...(inRow ? { tabIndex: 0 } : {})}
  >
    {lines.map(({ n, text, own }, i) => (
      <li
        key={own ? 'own' : n || `at ${i}`}
        className={own ? 'is-own' : undefined}
        aria-current={own ? 'true' : undefined}
        data-context={runOf(of, n)}
        data-context-text={text}
      >
        <span className="lg-n">{n > 0 ? n : null}</span>
        <span className="lg-said">{text}</span>
      </li>
    ))}
  </ol>
)

/** A line among the ones before and after it in its log, where it was written and the way to it in its job. In a row the lines go on to the side instead of wrapping. */
export const LineBody = ({ line, inRow = false }: { line: LogLine; inRow?: boolean }) => {
  const at = lineAt(line)
  const { currentData, isError } = useLinesAroundQuery(at ?? skipToken)
  const lines = nearLines(line, currentData)
  const own = lines.find((l) => l.own)
  return (
    <div className="open-row is-log is-near">
      <Near of={line} lines={lines} waiting={at !== null && !currentData && !isError} inRow={inRow} />
      <div className="open-side">
        <dl className="open-facts">
          <Fact name="Repository">{line.repo}</Fact>
          <Fact name="Workflow">{line.workflow}</Fact>
          <Fact name="Job">{line.job}</Fact>
          <Fact name="Step">{line.step}</Fact>
        </dl>
        <div className="lg-acts">
          <CopyButton variant="secondary" text={own?.text ?? line.text} subject="line" label="Copy line" />
          <RouteLink className="open-leave" to={runOf(line, own?.n)}>
            Open in Jobs
          </RouteLink>
        </div>
      </div>
    </div>
  )
}

/** The newest of the lines that say the same thing, and the jobs that wrote them. */
export const RepeatBody = ({ r }: { r: Repeat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [most, setMost] = useState(JOBS)
  const jobs = jobsOf(r.lines)
  const older = jobs.length - most
  return (
    <div className="open-row is-log">
      <CodeBlock code={flush([r.sample.text]).join('')} label="Log line" />
      <div className="open-side">
        <div className="open-runs">
          <p>
            {jobs.length === 1
              ? 'The job that wrote it'
              : `The ${formatCount(jobs.length)} jobs that wrote it`}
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
      </div>
    </div>
  )
}
