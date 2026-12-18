import { Button } from '../ui/Button'
import { Icon } from '../ui/Icon'

export type UnreachableProps = { detail: string; onRetry: () => void }

/** Blocking screen shown when the server configuration cannot be loaded; never substitutes sample data. */
export const Unreachable = ({ detail, onRetry }: UnreachableProps) => (
  <div className="error-state crash-state is-app" role="alert">
    <span className="error-icon" aria-hidden>
      <Icon name="alert" size={20} />
    </span>
    <p className="error-title">Cannot reach the Mitoshi server</p>
    <p className="error-detail">{detail}</p>
    <p className="error-hint">Check that the server is running and your connection is up, then try again.</p>
    <div className="crash-actions">
      <Button variant="primary" onClick={onRetry} icon="refresh">
        Try again
      </Button>
    </div>
  </div>
)
