import { memo, useState } from 'react'
import { clock } from '../../lib/format'
import { stamp } from '../../model/read'
import { Badge, CopyButton, KeyValueList, type KeyValueItem } from '../../ui'
import { OpenRow } from '../settings/OpenRow'
import { tenantName, type AuditEntry } from './derive'
import { readDetail } from './detail'
import type { Visit } from './visits'
import { outcomeOf, sentenceOf, whyOf } from './words'

const MOST_EARLIER = 10

const SHORT_HASH = 12

const Code = ({ text, subject }: { text: string; subject: string }) => (
  <span className="st-copy">
    <span>{text}</span>
    <CopyButton text={text} label={null} subject={subject} />
  </span>
)

const Earlier = ({ entries }: { entries: AuditEntry[] }) => {
  const shown = entries.slice(0, MOST_EARLIER)
  const rest = entries.length - shown.length
  return (
    <ul className="st-lines">
      {shown.map((e) => (
        <li key={e.seq}>
          <span className="st-copy">
            <span>
              <time dateTime={e.t}>{stamp(e.t).slice(11)}</time> <span className="muted">entry</span> {e.seq}{' '}
              <span className="muted">{e.hash.slice(0, SHORT_HASH)}</span>
            </span>
            <CopyButton text={e.hash} label={null} subject={`the hash of entry ${e.seq}`} />
          </span>
        </li>
      ))}
      {rest > 0 ? (
        <li className="muted">
          and {rest} more since {stamp(entries.at(-1)?.t ?? '').slice(11)}
        </li>
      ) : null}
    </ul>
  )
}

const code = (key: string, text: string, hint = ''): KeyValueItem[] =>
  text ? [{ key, value: <Code text={text} subject={`the ${key.toLowerCase()}`} />, hint }] : []

const factsOf = ({ newest: e, all }: Visit): KeyValueItem[] => {
  const { req, ip } = readDetail(e.detail).fields
  const said = (e.detail ?? '').replace(/\s*req=\S* ip=\S*$/, '')
  const why = outcomeOf(e) ? '' : whyOf(e)
  return [
    ...code('Person', e.actor),
    ...code('Action', e.action, why),
    ...code('Target', e.target),
    ...code('Detail', said),
    ...code('Time', `${stamp(e.t)} UTC`),
    ...code('Request', req ?? '', ip ? `from ${ip}` : ''),
    ...code('Hash', e.hash, `entry ${e.seq} of ${tenantName(e.tenant)}`),
    ...(all.length > 1 ? [{ key: 'The other times', value: <Earlier entries={all.slice(1)} /> }] : []),
  ]
}

/** What the log holds about an event, each code with a button that copies it. */
export const Facts = ({ visit }: { visit: Visit }) => (
  <div className="au-facts">
    <KeyValueList items={factsOf(visit)} />
  </div>
)

const Sentence = ({ visit, org }: { visit: Visit; org: string }) => {
  const { newest, all } = visit
  const { who, did, thing, after } = sentenceOf(newest, org)
  return (
    <span className="au-line">
      <time className="au-time" dateTime={newest.t}>
        {clock(newest.t)}
      </time>
      <span>
        <b>{who}</b> {did}
        {thing ? <b>{thing}</b> : null}
        {after}
        {all.length > 1 ? <span className="muted">, {all.length} times</span> : null}
      </span>
    </span>
  )
}

/** One thing that somebody did, as a sentence; it opens on what the log holds about it, for a person who has to prove it. */
export const EventRow = memo(({ visit, org }: { visit: Visit; org: string }) => {
  const [open, setOpen] = useState(false)
  const outcome = outcomeOf(visit.newest)
  return (
    <OpenRow
      id={`event-${visit.key}`}
      label={<Sentence visit={visit} org={org} />}
      open={open}
      onToggle={() => setOpen((was) => !was)}
      aside={
        outcome ? (
          <>
            <Badge tone="danger">{outcome}</Badge>
            {whyOf(visit.newest)}
          </>
        ) : null
      }
    >
      <Facts visit={visit} />
    </OpenRow>
  )
})
