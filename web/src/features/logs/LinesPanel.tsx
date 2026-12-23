import { useMemo, useRef, type ReactNode } from 'react'
import { TimeSeries } from '../../lib/chart'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { Cell, Segmented, Skeleton, useOpenRow, type PanelAction } from '../../ui'
import { barsOf, formatCount, linesLabel, loadedLabel } from './derive'
import { entryId } from './entries'
import { saveLines, toText } from './exportLines'
import { LogRow } from './LogRow'
import { RepeatRow } from './RepeatRow'
import type { Repeat } from './repeats'
import type { RowPick } from './rowOpen'
import type { LogResults } from './useLogResults'

/** What the panel of lines shows: each line, or the ones that say the same thing as one row. */
export type LogsView = 'lines' | 'repeated'

const views: { value: LogsView; label: string }[] = [
  { value: 'lines', label: 'Newest' },
  { value: 'repeated', label: 'Repeated' },
]

const about =
  'All that match over time, and under it the newest of them. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids.'

type Pick = { open: string | undefined; onPick: RowPick['onPick'] }

const Lines = ({ found, fleet, open, onPick }: Pick & { found: LogResults; fleet: boolean }) => {
  const list = useRef<HTMLUListElement>(null)
  const { rows, waiting } = useFirstRows(found.entries, entryId, open)
  useOpenRow(list, open)
  return (
    <ul ref={list} className="lg-list" aria-label="Log lines, newest first" style={roomFor(waiting)}>
      {rows.map(({ id, line }) => (
        <LogRow
          key={id}
          id={id}
          line={line}
          zone={found.zone}
          fleet={fleet}
          dated={found.dated}
          picked={id === open}
          onPick={onPick}
        />
      ))}
    </ul>
  )
}

const repeatId = (r: Repeat): string => r.key

const Repeats = ({ repeats, open, onPick }: Pick & { repeats: readonly Repeat[] }) => {
  const list = useRef<HTMLUListElement>(null)
  const { rows, waiting } = useFirstRows(repeats, repeatId, open)
  useOpenRow(list, open)
  return (
    <ul
      ref={list}
      className="lg-list"
      aria-label="Repeated lines, most frequent first"
      style={roomFor(waiting)}
    >
      {rows.map((r) => (
        <RepeatRow key={r.key} r={r} picked={r.key === open} onPick={onPick} />
      ))}
    </ul>
  )
}

const savesOf = ({ lines }: LogResults, query: string): PanelAction[] => [
  {
    label: `Save ${linesLabel(lines.length)} as text`,
    icon: 'download',
    disabled: lines.length === 0,
    run: () => saveLines(lines, 'txt', query, Date.now()),
  },
  {
    label: `Save ${linesLabel(lines.length)} as NDJSON`,
    icon: 'download',
    disabled: lines.length === 0,
    run: () => saveLines(lines, 'ndjson', query, Date.now()),
  },
  {
    label: `Copy ${linesLabel(lines.length)}`,
    icon: 'copy',
    disabled: lines.length === 0,
    copy: () => toText(lines),
  },
]

export type LinesPanelProps = Pick & {
  query: string
  found: LogResults
  repeats: readonly Repeat[]
  view: LogsView
  onView: (view: LogsView) => void
  fleet: boolean
  loading: boolean
  searching: boolean
  stale: boolean
  /** How much was searched, when it was not all. */
  covered: string | null
  /** What brings the logs that are not here, above the lines in the place of `covered`. */
  top?: ReactNode
  /** What to say when no line matches. */
  children: ReactNode
}

/** The lines that match, over time and one by one, in one panel that scrolls. */
export const LinesPanel = (p: LinesPanelProps) => {
  const { query, found, repeats, view, onView, fleet, loading, searching, stale, covered, top, children } = p
  const { lines, total, buckets } = found
  const bars = useMemo(() => barsOf(buckets), [buckets])
  const none = !loading && lines.length === 0
  const repeated = view === 'repeated'
  return (
    <Cell
      id="logs-lines"
      size="fill"
      title={repeated ? 'Repeated lines' : 'Lines'}
      info={covered ? `${about} ${covered}` : about}
      meta={
        loading
          ? undefined
          : repeated
            ? `${formatCount(repeats.length)} different in ${linesLabel(lines.length)}`
            : loadedLabel(lines.length, total)
      }
      metaReserve="0,000 of 00,000"
      busy={searching}
      stale={stale}
      data={lines}
      more={savesOf(found, query)}
      actions={none ? undefined : <Segmented label="Show" value={view} options={views} onChange={onView} />}
    >
      {loading ? (
        <Skeleton lines={12} />
      ) : (
        <>
          {none ? null : (
            <div className="lg-over">
              <TimeSeries label="Matching lines over time" form="stack" kind="count" {...bars} />
            </div>
          )}
          {top || covered ? <div className="lg-top">{top ?? <p>{covered}</p>}</div> : null}
          {none ? (
            children
          ) : repeated ? (
            <Repeats repeats={repeats} open={p.open} onPick={p.onPick} />
          ) : (
            <Lines found={found} fleet={fleet} open={p.open} onPick={p.onPick} />
          )}
          {total > lines.length && !none ? (
            <p className="lg-end">{`These are the newest ${formatCount(lines.length)} lines. A narrower query or a shorter time range finds older ones.`}</p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
