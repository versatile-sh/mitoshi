import { hhmm } from '../lib/format'
import { useClipboard } from '../lib/clipboard'
import { recoveryHint, toProblem } from '../lib/problem'
import { readAs } from '../lib/reads'
import { Badge } from './Badge'
import { Button } from './Button'
import { Icon } from './Icon'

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

export type ErrorStateProps = { error: unknown; onRetry?: () => void }

export const ErrorState = ({ error, onRetry }: ErrorStateProps) => {
  const p = toProblem(error)
  const [copied, copy] = useClipboard()
  if (p.pausedUntil !== null) return <PausedState until={p.pausedUntil} />
  return (
    <div className="error-state" role="alert">
      <span className="error-icon" aria-hidden>
        <Icon name="alert" size={20} />
      </span>
      <p className="error-title">{p.title}</p>
      {p.detail && p.detail.toLowerCase() !== p.title.toLowerCase() ? (
        <p className="error-detail">{p.detail}</p>
      ) : null}
      <p className="error-hint">
        {recoveryHint(p.code)}
        {p.retryAfterS ? ` Retry in ${p.retryAfterS}s.` : ''}
      </p>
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
      {onRetry ? (
        <Button onClick={() => readAs('fresh', onRetry)} icon="clock">
          Try again
        </Button>
      ) : null}
    </div>
  )
}
