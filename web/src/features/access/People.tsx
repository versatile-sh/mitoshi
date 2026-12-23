import { useState } from 'react'
import { useConfig } from '../../app/config'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { sessionOf } from '../../shell/session'
import { Badge, RelativeTime, SearchField } from '../../ui'
import { AskFirst, problemIn } from '../settings/AskFirst'
import { Group } from '../settings/Sheet'
import { useRevokeSessionsMutation } from './api'
import { Grants } from './Grants'
import type { ProviderRow, UserRow } from './types'

const SEARCH_FROM = 8

const nameOf = (u: UserRow): string => u.login || u.email || u.sub

/** The people whose name, address, provider or role holds every word of the search. */
export const peopleNamed = (users: readonly UserRow[], query: string): UserRow[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return users.filter((u) => {
    const all = [u.login, u.sub, u.email, u.provider, ...u.roles].join(' ').toLowerCase()
    return words.every((w) => all.includes(w))
  })
}

type PersonProps = { u: UserRow; provider: string; self: boolean; now: number }

const Person = ({ u, provider, self, now }: PersonProps) => {
  const [revoke] = useRevokeSessionsMutation()
  const about = [u.login && u.email ? u.email : '', provider, u.withoutGitHub ? 'no GitHub account' : '']
  return (
    <li>
      <div className="st-row is-who">
        <div className="st-text">
          <span className="st-name">
            {nameOf(u)} {self ? <Badge tone="neutral">You</Badge> : null}
          </span>
          <span className="st-help">{about.filter(Boolean).join(', ')}</span>
        </div>
        {u.grants.length > 0 ? (
          <Grants grants={u.grants} className="st-lines st-says" />
        ) : (
          <span className="st-says">No role from a line, only what the policy allows</span>
        )}
        <span className="st-when">
          {u.since ? (
            <span>
              Signed in <RelativeTime at={u.since} now={now} />
            </span>
          ) : null}
        </span>
        <AskFirst
          label="Sign out"
          name={`Sign ${nameOf(u)} out`}
          sure={self ? 'Sign myself out' : 'Sign out now'}
          doing="Signing out"
          onDo={async () =>
            problemIn(
              await revoke(u.login ? { login: u.login } : { sub: u.sub }),
              'The person was not signed out.',
            )
          }
        />
      </div>
    </li>
  )
}

/** Who is signed in now, the role each person got and from where, and the way to sign one out. */
export const People = ({ users, providers }: { users: UserRow[]; providers: ProviderRow[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const me = sessionOf(useConfig())
  const [query, setQuery] = useState('')
  const shown = peopleNamed(users, query)
  const names = new Map(providers.map((p) => [p.id, p.name]))
  return (
    <Group
      id="people"
      title="Signed in now"
      note={
        query.trim()
          ? `${shown.length} of ${plural(users.length, 'person', 'people')}`
          : plural(users.length, 'person', 'people')
      }
      {...(users.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label="Search the people"
                placeholder="Search by name or role"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {users.length === 0 ? (
        <p className="st-row muted">Nobody is signed in. A person shows here after the first sign-in.</p>
      ) : shown.length === 0 ? (
        <p className="st-row muted">Nobody who is signed in fits that.</p>
      ) : (
        <ul className="st-list" aria-label="Signed in now">
          {shown.map((u) => (
            <Person
              key={`${u.provider} ${u.login} ${u.sub}`}
              u={u}
              provider={names.get(u.provider) ?? u.provider}
              self={me.signedIn && me.name === u.login}
              now={now}
            />
          ))}
        </ul>
      )}
    </Group>
  )
}
