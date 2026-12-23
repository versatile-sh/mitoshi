import { memo } from 'react'
import { dayLabel } from '../../lib/chart/chartKit'
import { nameOf } from '../../lib/repo'
import { Badge, Icon, type Tone } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { firstLine, moreLabel, readable, runOf, timeOfDay } from './derive'
import { LineBody } from './LineBody'
import { useRowOpen, type RowPick } from './rowOpen'
import type { LogLevel, LogLine } from './types'

/** The tone of a line's level as a badge. */
export const levelTone: Record<LogLevel, Tone> = { info: 'neutral', warn: 'warn', error: 'danger' }

/** A line is placed by its job and step or, in a `fleet`, by its repository and job. `dated` puts the day before the clock. */
export type LogRowProps = RowPick & {
  id: string
  line: LogLine
  zone: string
  fleet?: boolean
  dated?: boolean
}

const shown = ['id', 'zone', 'fleet', 'dated', 'picked', 'onPick'] as const

const sameRow = (a: LogRowProps, b: LogRowProps): boolean => shown.every((k) => a[k] === b[k])

/** One line on one row: when, how bad, where and what it says first. Its name says all of it, so an answer that brings the same line again draws nothing. */
export const LogRow = memo(({ id, line, zone, fleet = false, dated = false, ...pick }: LogRowProps) => {
  const [open, toggle] = useRowOpen(id, pick)
  const { head, more } = firstLine(readable(line.text))
  const at = Date.parse(line.t)
  const clock = timeOfDay(at, true, zone)
  return (
    <li
      className={open ? 'lg-row is-open' : 'lg-row'}
      data-context={runOf(line)}
      data-context-text={line.text}
    >
      <button
        type="button"
        className={dated ? 'lg-head is-dated' : 'lg-head'}
        aria-expanded={open}
        onClick={toggle}
      >
        <Icon
          name={pick.onPick ? 'chevron-right' : 'chevron-down'}
          className={pick.onPick || open ? 'row-caret' : 'row-caret is-closed'}
        />
        <span className="lg-time mono">{dated ? `${dayLabel(at, zone)} ${clock}` : clock}</span>
        <Badge tone={levelTone[line.level]}>{line.level}</Badge>
        <ClipText className="lg-place" tabbable={false}>
          {fleet ? `${nameOf(line.repo)} / ${line.job}` : `${line.job} / ${line.step}`}
        </ClipText>
        <span className="lg-words mono">
          <span className="clip">{head}</span>
          {more > 0 ? <span className="lg-more">{moreLabel(more)}</span> : null}
        </span>
      </button>
      {open && !pick.onPick ? <LineBody line={line} inRow /> : null}
    </li>
  )
}, sameRow)
LogRow.displayName = 'LogRow'
