import { useNow } from '../../lib/now'
import { Icon, RelativeTime } from '../../ui'
import { messageAnswer } from './lately'
import { sentence } from './sentence'
import type { Delivery } from './types'

/** Whether a message arrived, as an icon as high as the line beside it. */
export const ToldIcon = ({ d }: { d: Pick<Delivery, 'outcome'> }) => {
  const sent = d.outcome === 'sent'
  return (
    <span className={sent ? 'al-told is-ok' : 'al-told is-bad'}>
      <Icon name={sent ? 'check' : 'x'} size={14} label={sent ? 'Sent' : 'Not sent'} />
    </span>
  )
}

/** What became of a message, in one line with its time. */
export const Told = ({ d, short = false }: { d: Delivery; short?: boolean }) => {
  const now = useNow(60_000)
  return (
    <span className="al-said">
      <ToldIcon d={d} />
      <span>
        {short ? (d.outcome === 'sent' ? 'Sent' : 'Failed') : `${sentence(messageAnswer(d))},`}{' '}
        <RelativeTime at={d.at} now={now} />
      </span>
    </span>
  )
}
