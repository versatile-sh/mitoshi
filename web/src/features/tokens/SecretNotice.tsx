import { Button, CopyButton } from '../../ui'
import { showAnswer } from '../settings/settingAnchor'

const focusIn = (row: Element | null | undefined): void =>
  row?.querySelector<HTMLElement>('button')?.focus({ preventScroll: true })

const showSecret = (row: HTMLElement | null): void => {
  showAnswer(row)
  focusIn(row)
}

/** The secret of a token just created: shown once with a copy button, which has the focus, and gone when dismissed or when the page reloads. The focus then goes back to the row above, whose button made it. */
export const SecretNotice = ({
  name,
  secret,
  onDone,
}: {
  name: string
  secret: string
  onDone: () => void
}) => (
  <div ref={showSecret} className="st-row tk-secret" role="status">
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
        <Button
          variant="ghost"
          onClick={(e) => {
            focusIn(e.currentTarget.closest('.tk-secret')?.previousElementSibling)
            onDone()
          }}
        >
          Done
        </Button>
      </span>
    </div>
  </div>
)
