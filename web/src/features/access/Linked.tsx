import { useState } from 'react'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { useSettled } from '../../lib/settled'
import { ErrorState, RelativeTime, SearchField, Skeleton } from '../../ui'
import { AskFirst, problemIn } from '../settings/AskFirst'
import { Group } from '../settings/Sheet'
import { useLinksQuery, useReleaseMutation } from './api'
import type { LinkRow, Links, UserRow } from './types'

const SEARCH_FROM = 8

/** The links whose account, provider or id holds every word of the search. */
export const linksNamed = (rows: readonly LinkRow[], query: string): LinkRow[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return rows.filter((l) => {
    const all = [l.login, l.provider, l.issuer, l.sub].join(' ').toLowerCase()
    return words.every((w) => all.includes(w))
  })
}

/** How many accounts there are, or how many of them fit the search. */
export const countOf = (all: Links, shown: Links, query: string): string => {
  if (query.trim() === '')
    return all.more
      ? `The newest ${all.rows.length}, search for the others`
      : plural(all.rows.length, 'account')
  if (!all.more) return `${shown.rows.length} of ${plural(all.rows.length, 'account')}`
  return shown.more ? `The newest ${shown.rows.length} that fit` : `${shown.rows.length} that fit`
}

const Whose = ({ l }: { l: LinkRow }) => {
  const at = l.provider || <span className="mono">{l.issuer}</span>
  return (
    <span className="st-says ac-whose">
      <span className="ac-owner">
        Belongs to <span className="mono">{l.sub}</span>
        {l.issuer ? <> of {at}</> : null}
      </span>
      <span className="ac-loses">Signs {l.login} out and ends their API tokens</span>
    </span>
  )
}

const Mail = ({ address }: { address: string | undefined }) =>
  address ? <span className="st-help">{address}</span> : null

type LinkRowsProps = { rows: readonly LinkRow[]; users: readonly UserRow[]; now: number }

/** The accounts with the person each one belongs to; releasing one asks once, in the row, which says meanwhile what that person loses. */
export const LinkRows = ({ rows, users, now }: LinkRowsProps) => {
  const [release] = useReleaseMutation()
  const mails = new Map(users.map((u) => [u.login.toLowerCase(), u.email]))
  return (
    <ul className="st-list" aria-label="Linked GitHub accounts">
      {rows.map((l) => (
        <li key={l.login}>
          <div className="st-row is-who">
            <div className="st-text">
              <span className="st-name">{l.login}</span>
              <Mail address={mails.get(l.login.toLowerCase())} />
            </div>
            <Whose l={l} />
            <span className="st-when">
              <span>
                Linked <RelativeTime at={l.since} now={now} />
              </span>
            </span>
            <AskFirst
              label="Release"
              name={`Release ${l.login}, sign them out and end their API tokens`}
              sure="Release now"
              doing="Releasing"
              onDo={async () => problemIn(await release(l), 'The account was not released.')}
            />
          </div>
        </li>
      ))}
    </ul>
  )
}

/** The GitHub accounts that people of the sign-in providers linked. One account belongs to one person, so that somebody with a new id at the provider needs the old link released. */
export const Linked = ({ users }: { users: UserRow[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [query, setQuery] = useState('')
  const all = useLinksQuery('')
  const asked = useSettled(query.trim())
  const far = all.data?.more === true && query.trim() !== ''
  const found = useLinksQuery(asked, { skip: !far })
  if (all.isError && isNotFound(all.error)) return null
  const near = all.data ? { rows: linksNamed(all.data.rows, query), more: false } : null
  const shown = far ? (found.data ?? near) : near
  const failed = all.isError ? all : far && found.isError ? found : null
  return (
    <Group
      id="links"
      title="Linked GitHub accounts"
      note={
        <>
          {all.data && shown ? `${countOf(all.data, shown, query)}. ` : ''}
          Release one when its person has a new id at the provider. It ends their sessions and API tokens, and
          the next sign-in asks for a GitHub account again.
        </>
      }
      {...(all.data && (all.data.more || all.data.rows.length >= SEARCH_FROM)
        ? {
            tools: (
              <SearchField
                label="Search the linked accounts"
                placeholder="Account or id"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {failed ? (
        <div className="st-blank">
          <ErrorState error={failed.error} onRetry={() => void failed.refetch()} />
        </div>
      ) : !shown ? (
        <div className="st-blank">
          <Skeleton lines={3} />
        </div>
      ) : shown.rows.length === 0 ? (
        <p className="st-row muted">
          {query.trim()
            ? 'No linked account fits that.'
            : 'None yet. A person links one after the first sign-in with a provider other than GitHub.'}
        </p>
      ) : (
        <LinkRows rows={shown.rows} users={users} now={now} />
      )}
    </Group>
  )
}
