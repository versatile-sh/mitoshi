import { Button, CopyButton, Note } from '../../ui'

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
  <div className="tk-secret" role="status">
    <Note icon="key">
      Copy the token <strong>{name}</strong> now. It is shown once and cannot be read again.
    </Note>
    <div className="tk-secret-row">
      <code className="mono tk-secret-value">{secret}</code>
      <CopyButton text={secret} subject="token" variant="primary" />
      <Button variant="ghost" onClick={onDone}>
        Done
      </Button>
    </div>
  </div>
)
