import { memo } from 'react'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Badge, Icon, RelativeTime } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { firstLine, formatCount, readable } from './derive'
import { RepeatBody } from './LineBody'
import { levelTone } from './LogRow'
import type { Repeat } from './repeats'
import { useRowOpen, type RowPick } from './rowOpen'

/** Lines that say the same thing as one row: how often, how bad, in which repositories and when last. */
export const RepeatRow = memo(({ r, ...pick }: RowPick & { r: Repeat }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [open, toggle] = useRowOpen(r.key, pick)
  const { sample, lines, repos } = r
  const [only, second] = repos
  return (
    <li className={open ? 'lg-row is-open' : 'lg-row'}>
      <button type="button" className="lg-head is-repeat" aria-expanded={open} onClick={toggle}>
        <Icon
          name={pick.onPick ? 'chevron-right' : 'chevron-down'}
          className={pick.onPick || open ? 'row-caret' : 'row-caret is-closed'}
        />
        <span className="lg-times mono">{`${formatCount(lines.length)}×`}</span>
        <Badge tone={levelTone[sample.level]}>{sample.level}</Badge>
        <ClipText className="lg-place" tabbable={false}>
          {only && !second ? nameOf(only) : `${formatCount(repos.length)} repositories`}
        </ClipText>
        <span className="lg-words mono">
          <span className="clip">{firstLine(readable(sample.text)).head}</span>
        </span>
        <span className="lg-last">
          <RelativeTime at={sample.t} now={now} />
        </span>
      </button>
      {open && !pick.onPick ? <RepeatBody r={r} /> : null}
    </li>
  )
})
RepeatRow.displayName = 'RepeatRow'
