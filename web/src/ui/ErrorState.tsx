import { useContext } from 'react'
import { hhmm } from '../lib/format'
import { useClipboard } from '../lib/clipboard'
import { asSentence, isLate, recoveryHint, toProblem, UNREAD } from '../lib/problem'
import { shortRepo } from '../lib/repo'
import { Badge } from './Badge'
import { Button } from './Button'
import { Icon } from './Icon'
import { OrgScope } from './OrgScope'
import { RetryButton } from './RetryButton'

const PausedState = ({ until }: { until: Date }) => (
  <div className="error-state" role="status">
    <span className="error-icon" aria-hidden>
      <Icon name="clock" size={20} />
    </span>
    <p className="error-title">GitHub rate limit reached</p>
    <p className="error-detail">
      Mitoshi resumes at {hhmm(until)}. Stored data stays visible where there is any.
    </p>
  </div>
)

export type ErrorStateProps = { error: unknown; onRetry?: () => void; repo?: string | undefined }

/** What a part says that could not be read, with a way to ask again. An answer about one repository alone names it: `repo`. */
export const ErrorState = ({ error, onRetry, repo }: ErrorStateProps) => {
  const org = useContext(OrgScope)
  const p = toProblem(error)
  const title = repo && !isLate(p) ? `${shortRepo(repo, org)} could not be read` : p.title
  const [copied, copy] = useClipboard()
  if (p.pausedUntil !== null) return <PausedState until={p.pausedUntil} />
  const hint = recoveryHint(p)
  return (
    <div className="error-state" role="alert">
      <span className="error-icon" aria-hidden>
        <Icon name={isLate(p) ? 'clock' : 'alert'} size={20} />
      </span>
      <p className="error-title">{title}</p>
      {p.detail && p.detail.toLowerCase() !== title.toLowerCase() ? (
        <p className="error-detail">{asSentence(p.detail)}</p>
      ) : null}
      {hint ? <p className="error-hint">{hint}</p> : null}
      {p.code === UNREAD ? null : (
        <div className="error-meta">
          <Badge tone="danger">{p.code}</Badge>
          {p.status > 0 ? <span className="mono muted">HTTP {p.status}</span> : null}
          {p.requestId ? (
            <button
              type="button"
              className="error-reqid mono"
              onClick={() => void copy(p.requestId)}
              title="Copy the request id"
            >
              <span className="muted">request id</span> {p.requestId}
              <Icon name={copied ? 'check' : 'copy'} size={12} />
              <span className="visually-hidden">{copied ? 'Copied' : 'Copy request id'}</span>
            </button>
          ) : null}
        </div>
      )}
      {p.code === 'not_loaded' ? (
        <Button onClick={() => location.reload()} icon="refresh">
          Reload the page
        </Button>
      ) : onRetry ? (
        <RetryButton error={error} onRetry={onRetry} />
      ) : null}
    </div>
  )
}
