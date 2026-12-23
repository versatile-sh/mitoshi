import { Button, CopyButton } from '../../ui'

/** The secret of a token just created: shown once with a copy button, gone when dismissed or when the page reloads. */
export const SecretNotice = ({
  name,
  secret,
  onDone,
}: {
  name: string
  secret: string
  onDone: () => void
}) => (
  <div className="st-row tk-secret" role="status">
    <div className="st-text">
      <span className="st-name">
        Copy the token <strong>{name}</strong> now
      </span>
      <span className="st-help">It is shown once and cannot be read again.</span>
    </div>
    <div className="st-fact tk-secret-row">
      <code className="mono tk-secret-value">{secret}</code>
      <span className="tk-secret-acts">
        <CopyButton text={secret} subject="token" variant="primary" />
        <Button variant="ghost" onClick={onDone}>
          Done
        </Button>
      </span>
    </div>
  </div>
)
