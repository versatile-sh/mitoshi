import { useCallback, useContext, useMemo } from 'react'
import { useConfig } from '../../app/config'
import { usePlace } from '../../app/route'
import { useFirstRows, roomFor } from '../../lib/firstRows'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import { isNotFound } from '../../lib/problem'
import { Button, ErrorState, LinkButton, OrgScope, Skeleton, Tip } from '../../ui'
import { Foot } from '../settings/Foot'
import { Notice } from '../settings/Notice'
import { Group, Sheet } from '../settings/Sheet'
import { settingId, useShownSetting } from '../settings/settingAnchor'
import { exportUrl, useAuditChainQuery, useAuditPageInfiniteQuery } from './api'
import { chainLook, type AuditPageData } from './derive'
import { EventRow } from './EventRow'
import { FilterForm } from './FilterForm'
import { filtersPlace, isFiltered, readFilters, type AuditFilters } from './filters'
import { byDay, dayOf, dayText, visitsOf, type Visit } from './visits'
import './audit.css'

type AuditQuery = {
  data?: { pages: AuditPageData[] } | undefined
  isError: boolean
  error?: unknown
  hasNextPage: boolean
  isFetchingNextPage: boolean
  refetch: () => unknown
  fetchNextPage: () => unknown
}

const keyOf = (v: Visit): string => v.key

const Older = ({ query, read, found }: { query: AuditQuery; read: number; found: number }) => {
  if (!query.hasNextPage) return null
  return (
    <p className="st-row muted">
      <span>
        {found === 0
          ? 'None of the newest events fits. '
          : `These are the newest ${plural(read, 'event')}${read > found ? ` on ${found} lines` : ''}. `}
        <Button
          busy={query.isFetchingNextPage}
          busyLabel="Reading"
          onClick={() => void query.fetchNextPage()}
        >
          Show older ones
        </Button>
      </span>
    </p>
  )
}

const Days = ({ visits }: { visits: Visit[] }) => {
  const org = useContext(OrgScope)
  const { timezone } = usePrefs()
  const today = dayOf(useNow(RELATIVE_TICK_MS), timezone)
  const { rows, waiting } = useFirstRows(visits, keyOf)
  return (
    <div className="au-days" style={roomFor(waiting)}>
      {byDay(rows).map(({ day, visits: of }) => (
        <section key={day} aria-label={dayText(day, today)}>
          <h4 className="au-day">{dayText(day, today)}</h4>
          <ul className="st-list">
            {of.map((v) => (
              <li key={v.key}>
                <EventRow visit={v} org={org} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

const Events = ({ query, filtered }: { query: AuditQuery; filtered: boolean }) => {
  const { timezone } = usePrefs()
  const pages = query.data?.pages
  const entries = useMemo(() => pages?.flatMap((p) => p.entries) ?? [], [pages])
  const visits = useMemo(() => visitsOf(entries, timezone), [entries, timezone])
  if (!pages)
    return (
      <div className="st-blank">
        {query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <Skeleton lines={8} />
        )}
      </div>
    )
  if (visits.length === 0 && !query.hasNextPage)
    return (
      <p className="st-row muted">
        {filtered
          ? 'No event fits these filters.'
          : 'Nothing yet. Sign-ins, reads of a repository and changes of a setting stand here as they happen.'}
      </p>
    )
  return (
    <>
      <Days visits={visits} />
      <Older query={query} read={entries.length} found={visits.length} />
    </>
  )
}

const NO_FILE = 'The demo has no file to download.'

const Download = ({ filters, format }: { filters: AuditFilters; format: 'csv' | 'ndjson' }) => {
  const name = format.toUpperCase()
  const demo = useConfig().mode === 'demo'
  return demo ? (
    <Tip tip={NO_FILE}>
      <Button icon="download" disabled aria-label={`Download as ${name}`}>
        {name}
      </Button>
    </Tip>
  ) : (
    <LinkButton
      variant="secondary"
      icon="download"
      href={exportUrl(filters, format)}
      label={`Download as ${name}`}
      download
    >
      {name}
    </LinkButton>
  )
}

const Proof = ({ filters }: { filters: AuditFilters }) => {
  const { data, isError } = useAuditChainQuery()
  const look = chainLook(isError ? null : data)
  const row = useShownSetting('chain')
  const text = <span>{look.text}</span>
  return (
    <Foot
      label="Proof that nothing was changed"
      id={settingId('chain')}
      rowRef={row}
      tone={look.broken ? 'danger' : undefined}
      state={look.why ? <Tip tip={look.why}>{text}</Tip> : text}
    >
      <Download filters={filters} format="csv" />
      <Download filters={filters} format="ndjson" />
    </Foot>
  )
}

const Log = ({ filters, query }: { filters: AuditFilters; query: AuditQuery }) => {
  const { refetch } = query
  const again = useCallback(() => void refetch(), [refetch])
  const filtered = isFiltered(filters)
  return (
    <Sheet tab="audit" foot={<Proof filters={filters} />}>
      <Group
        id="events"
        title="Events"
        note={
          filtered
            ? 'Only the ones that fit, the newest first.'
            : 'The newest first. Reading them is an event too.'
        }
        tools={<FilterForm key={filtersPlace(filters)} applied={filters} onAgain={again} />}
      >
        <Events key={filtersPlace(filters)} query={query} filtered={filtered} />
      </Group>
    </Sheet>
  )
}

/** Who did what on this server, day by day and in sentences, with why it was refused; filters that live in the address, the proof that nothing was changed, and the download. */
export const AuditPage = () => {
  const filters = readFilters(usePlace())
  const query = useAuditPageInfiniteQuery(filters)
  if (query.isError && isNotFound(query.error))
    return (
      <Notice
        tab="audit"
        title="Only an administrator or an auditor can open this"
        why="Ask an administrator of this server for the auditor role: it reads the audit log and nothing else."
      />
    )
  return <Log filters={filters} query={query} />
}
