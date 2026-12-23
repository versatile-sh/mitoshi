import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { Button, Icon, RelativeTime } from '../../ui'
import { Setting } from '../settings/Setting'
import { useTestSinkMutation } from './api'
import type { AlertSink, Delivery } from './types'

const answer = (d: Delivery): string => {
  const said =
    d.outcome === 'sent'
      ? `answered ${d.status} in ${d.ms} ms`
      : `${d.outcome === 'dropped' ? 'not sent' : 'failed'}${d.error ? `: ${d.error}` : ''}`
  return `${said.charAt(0).toUpperCase()}${said.slice(1)}`
}

/** What became of a message, in one line with its time. */
export const Said = ({ d }: { d: Delivery }) => {
  const now = useNow(60_000)
  const sent = d.outcome === 'sent'
  return (
    <span className="al-said">
      <Icon
        name={sent ? 'check' : 'x'}
        size={14}
        className={sent ? 'is-ok' : 'is-bad'}
        label={sent ? 'Sent' : 'Failed'}
      />
      <span>
        {answer(d)}, <RelativeTime at={d.at} now={now} />
      </span>
    </span>
  )
}

export const NOTHING_SENT = 'Nothing was sent since the server started.'

export type SinkTestProps = {
  /** The saved sink; none for a new one, which has nothing to test yet. */
  s: AlertSink | undefined
  last: Delivery | undefined
  /** True while the form holds changes that a test would not use. */
  unsaved?: boolean
  onSent: () => void
}

/** Sends one message now and says what came back, in the place that names the last message before that. */
export const SinkTest = ({ s, last, unsaved = false, onSent }: SinkTestProps) => {
  const [test, tested] = useTestSinkMutation()
  const send = async () => {
    if (!s) return
    await test(s.id)
    onSent()
  }
  const shown = tested.data ?? last
  return (
    <Setting
      id="sink-test"
      label="Test message"
      help="It goes out at once, to the address that is saved."
      aside={
        <span role="status">
          {tested.isLoading ? (
            'Waiting for the answer'
          ) : !s || unsaved ? (
            'Save first, then send one to see that it arrives.'
          ) : tested.error ? (
            <span className="field-error">{toProblem(tested.error).detail}</span>
          ) : shown ? (
            <>
              {shown.event === 'test' ? null : 'Last message: '}
              <Said d={shown} />
            </>
          ) : (
            NOTHING_SENT
          )}
        </span>
      }
    >
      <Button
        variant="secondary"
        disabled={!s?.enabled || unsaved || tested.isLoading}
        onClick={() => void send()}
      >
        {tested.isLoading ? 'Sending' : 'Send a test message'}
      </Button>
    </Setting>
  )
}
