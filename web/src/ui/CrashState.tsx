import { isChunkError } from '../lib/chunkError'
import { Button } from './Button'
import { Icon } from './Icon'

export type CrashStateProps = { error: unknown; onRetry?: () => void; scope?: 'route' | 'app' }

const reload = (): void => {
  location.reload()
}

/** Fallback of an error boundary: a stale build offers Reload, any other render failure offers Try again and Reload. */
export const CrashState = ({ error, onRetry, scope = 'route' }: CrashStateProps) => {
  const stale = isChunkError(error)
  const detail = !stale && error instanceof Error ? error.message.slice(0, 200) : null
  return (
    <div
      className={scope === 'app' ? 'error-state crash-state is-app' : 'error-state crash-state'}
      role="alert"
    >
      <span className="error-icon" aria-hidden>
        <Icon name="alert" size={20} />
      </span>
      <p className="error-title">{stale ? 'This page is out of date' : 'This page could not be shown'}</p>
      {detail ? <p className="error-detail mono">{detail}</p> : null}
      <p className="error-hint">
        {stale
          ? 'Mitoshi was updated while this tab was open, or the connection dropped. Reload to continue.'
          : 'Something unexpected broke while drawing it. Your data is safe. Try again, or reload the page.'}
      </p>
      <div className="crash-actions">
        {!stale && onRetry ? (
          <Button variant="primary" onClick={onRetry} icon="clock">
            Try again
          </Button>
        ) : null}
        <Button variant={stale || !onRetry ? 'primary' : 'secondary'} onClick={reload} icon="refresh">
          Reload
        </Button>
      </div>
    </div>
  )
}
