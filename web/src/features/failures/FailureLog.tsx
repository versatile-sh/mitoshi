import { runHref } from '../../app/route'
import { Button, RouteLink, Skeleton } from '../../ui'
import { useDiagnosisQuery } from '../diagnosis/api'
import type { RunSummary } from '../../model/types'
import { codeParts, failureOf, logLinesOf } from './logLines'
import type { Cause } from './report'
import '../diagnosis/diagnosis.css'

type RunKey = Pick<RunSummary, 'repo' | 'id' | 'attempt'>

const keyOf = ({ repo, id, attempt }: RunKey): RunKey => ({ repo, id, attempt })

/** What the logs of a run say of its failures; the read starts when a row that needs it is open. */
export const useRunLog = (run: RunKey) => useDiagnosisQuery(keyOf(run))

/** The way to a run, named for what it does: it leaves the page. With a `cause` it lands on the line that failed. */
export const OpenRun = ({ run, cause }: { run: RunKey; cause?: Cause | undefined }) => {
  const { data } = useRunLog(run)
  const f = cause ? failureOf(data?.failures ?? [], cause) : undefined
  return (
    <RouteLink
      className="fail-open-run"
      to={runHref(keyOf(run), {
        tab: 'failures',
        ...(f ? { job: f.job_id } : {}),
        ...(f?.step_number ? { step: f.step_number } : {}),
        ...(f?.log_line ? { line: f.log_line } : {}),
      })}
    >
      Open the run
    </RouteLink>
  )
}

/** The log lines of one run where a cause was read, with the failing one marked; that one is there at once, the lines around it follow. */
export const FailureLog = ({ run, cause }: { run: RunKey; cause: Cause }) => {
  const { data, isLoading, isError, refetch } = useRunLog(run)
  const { lines, focus } = logLinesOf(cause, failureOf(data?.failures ?? [], cause))
  return (
    <>
      <pre
        className={isLoading ? 'excerpt fail-lines is-reading' : 'excerpt fail-lines'}
        tabIndex={0}
        aria-label="Log lines"
        aria-busy={isLoading}
      >
        {lines.map((line, i) => (
          <code key={`${i}-${line}`} className={i === focus ? 'ex-line is-focus' : 'ex-line'}>
            {line || ' '}
          </code>
        ))}
        {isLoading ? <code className="ex-line muted">Reading the lines around it</code> : null}
      </pre>
      {isError ? (
        <p className="fail-note">
          The lines around it could not be read.{' '}
          <Button variant="ghost" onClick={() => void refetch()}>
            Try again
          </Button>
        </p>
      ) : null}
    </>
  )
}

/** The place of log lines that are on their way. */
export const ReadingLog = () => (
  <div className="fail-lines is-reading" role="status">
    <Skeleton lines={4} />
    <p className="fail-note">Reading the logs of this run from GitHub.</p>
  </div>
)

/** A sentence of the server with its commands set as code. */
export const Said = ({ text }: { text: string }) => (
  <>
    {codeParts(text).map((p, i) =>
      p.code ? (
        <code key={i} className="mono">
          {p.text}
        </code>
      ) : (
        p.text
      ),
    )}
  </>
)
