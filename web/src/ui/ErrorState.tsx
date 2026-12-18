import { useClipboard } from '../lib/clipboard'
import type { Problem } from '../model/problem'
import { Badge } from './Badge'
import { Button } from './Button'
import { Icon } from './Icon'
import './errorstate.css'

export const ErrorState = ({ problem }: { problem: Problem }) => {
  const [copied, copy] = useClipboard()
  const id = problem.request_id
  return (
    <div className="error-state" role="alert">
      <Icon name="alert" size={20} className="error-state-icon" />
      <div className="error-state-text">
        <p className="error-state-title">{problem.title}</p>
        {problem.detail ? <p className="error-state-detail">{problem.detail}</p> : null}
        {problem.retry_after_s ? (
          <p className="error-state-detail">Try again in {problem.retry_after_s} s.</p>
        ) : null}
        <div className="error-state-meta">
          <Badge tone="danger">{problem.code}</Badge>
          <span className="mono muted">HTTP {problem.status}</span>
          {id ? (
            <Button
              variant="ghost"
              icon={copied ? 'check' : 'copy'}
              onClick={() => void copy(id)}
              aria-label={`Copy request id ${id}`}
            >
              <span className="mono">{id}</span>
            </Button>
          ) : null}
        </div>
      </div>
    </div>
  )
}
