import { useState } from 'react'
import { recoveryHint, toProblem } from '../lib/problem'
import { Badge } from './Badge'
import { Button } from './Button'
import { Icon } from './Icon'

export type ErrorStateProps = { error: unknown; onRetry?: () => void }

export const ErrorState = ({ error, onRetry }: ErrorStateProps) => {
  const p = toProblem(error)
  const [copied, setCopied] = useState(false)
  const copy = () => {
    void navigator.clipboard.writeText(p.requestId).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    })
  }
  return (
    <div className="error-state" role="alert">
      <span className="error-icon" aria-hidden>
        <Icon name="alert" size={20} />
      </span>
      <p className="error-title">{p.title}</p>
      {p.detail ? <p className="error-detail">{p.detail}</p> : null}
      <p className="error-hint">
        {recoveryHint(p.code)}
        {p.retryAfterS ? ` Retry in ${p.retryAfterS}s.` : ''}
      </p>
      <div className="error-meta">
        <Badge tone="danger">{p.code}</Badge>
        {p.status > 0 ? <span className="mono muted">HTTP {p.status}</span> : null}
        {p.requestId ? (
          <button type="button" className="error-reqid mono" onClick={copy} title="Copy the request id">
            <span className="muted">request id</span> {p.requestId}
            <Icon name={copied ? 'check' : 'copy'} size={12} />
            <span className="visually-hidden">{copied ? 'Copied' : 'Copy request id'}</span>
          </button>
        ) : null}
      </div>
      {onRetry ? (
        <Button onClick={onRetry} icon="clock">
          Try again
        </Button>
      ) : null}
    </div>
  )
}
