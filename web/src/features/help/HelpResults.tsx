import { Fragment, useEffect, useMemo, useRef, type ReactNode } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { plural } from '../../lib/format'
import type { Query, Range } from '../../lib/match'
import { Empty } from '../../ui'
import { pieceOf, type HelpEntry, type HelpFound } from './helpIndex'
import type { HelpPlace } from './helpStore'

const Marked = ({ text, ranges }: { text: string; ranges: readonly Range[] }) => (
  <>
    {ranges.map(([start, end], i) => (
      <Fragment key={start}>
        {text.slice(ranges[i - 1]?.[1] ?? 0, start)}
        <mark>{text.slice(start, end)}</mark>
      </Fragment>
    ))}
    {text.slice(ranges.at(-1)?.[1] ?? 0)}
  </>
)

type Asked = { query: Query; onOpen: (place: HelpPlace) => void }

const Hit = ({ entry, query, onOpen }: Asked & { entry: HelpEntry }) => {
  const { piece, marks } = pieceOf(query, entry)
  return (
    <button type="button" className="help-hit" onClick={() => onOpen(entry.to)}>
      <span className="help-hit-name">
        <Marked text={entry.label} ranges={marks.label} />
      </span>
      <span className="help-hit-where">{entry.where}</span>
      {piece === '' ? null : (
        <span className="help-hit-text">
          <Marked text={piece} ranges={marks.detail} />
        </span>
      )}
    </button>
  )
}

const idOf = (entry: HelpEntry): string => entry.id

const Hits = ({ entries, ...asked }: Asked & { entries: readonly HelpEntry[] }) => {
  const { rows, waiting } = useFirstRows(entries, idOf)
  return (
    <ul className="help-hits" style={roomFor(waiting)}>
      {rows.map((entry) => (
        <li key={entry.id}>
          <Hit entry={entry} {...asked} />
        </li>
      ))}
    </ul>
  )
}

export type HelpResultsProps = Asked & {
  find: string
  found: HelpFound
  /** What stands after the results while the guides load, or when they cannot be loaded. */
  rest: ReactNode
}

/** What Help has about a text: the places with every word, then the ones with some of them. */
export const HelpResults = ({ find, found: { entries, whole }, rest, ...asked }: HelpResultsProps) => {
  const top = useRef<HTMLDivElement>(null)
  const { query } = asked
  const all = useMemo(() => entries.slice(0, whole), [entries, whole])
  const some = useMemo(() => entries.slice(whole), [entries, whole])
  useEffect(
    function startAtTheTop() {
      top.current?.scrollIntoView({ block: 'start' })
    },
    [query],
  )
  return (
    <div className="help-results" ref={top}>
      <p className="visually-hidden" role="status">
        {rest ? '' : plural(entries.length, 'result')}
      </p>
      {all.length > 0 ? <Hits entries={all} {...asked} /> : null}
      {some.length > 0 ? (
        <>
          <p className="help-some">
            {all.length > 0
              ? 'These have some of the words'
              : 'No place has all of these words. These have some of them.'}
          </p>
          <Hits entries={some} {...asked} />
        </>
      ) : null}
      {rest ??
        (entries.length === 0 ? (
          <Empty title={`Nothing in Help about “${find.trim()}”`}>
            Try one word, or another word for it.
          </Empty>
        ) : null)}
    </div>
  )
}
