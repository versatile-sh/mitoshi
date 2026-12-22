import { Empty, Icon, type IconName } from '../../ui'
import { ms } from '../e2e/derive'
import type { Difference, DifferenceKind } from './compare'

const sign: Record<DifferenceKind, IconName> = {
  result: 'x',
  here: 'plus',
  there: 'slash',
  time: 'clock',
  request: 'link',
  console: 'terminal',
}

/** What went another way in the other attempt; a row goes to its step. */
export const Differences = ({
  items,
  name,
  onPick,
}: {
  items: readonly Difference[]
  name: string
  onPick: (d: Difference) => void
}) =>
  items.length === 0 ? (
    <Empty title="No differences">
      The steps and their results, the answers of the network and the errors of the console are the same in{' '}
      {name}.
    </Empty>
  ) : (
    <ul className="replay-differences">
      {items.map((d, i) => (
        <li key={i}>
          <button type="button" className="replay-difference" onClick={() => onPick(d)}>
            <Icon name={sign[d.kind]} size={14} />
            <span className="replay-difference-text">
              <span className="replay-difference-name">{d.text}</span>
              <span className="muted">{d.detail}</span>
            </span>
            <span className="replay-time">{ms(d.at)}</span>
          </button>
        </li>
      ))}
    </ul>
  )
