import { useState } from 'react'
import { useConfig } from '../../app/config'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { sessionOf } from '../../shell/session'
import { Badge, Button, RelativeTime, SearchField, Tip } from '../../ui'
import { Group, useLocked } from '../settings/Sheet'
import { useRevokeSessionsMutation } from './api'
import type { GrantRow, ProviderRow, UserRow } from './types'
import { reachText, roleName, roleTone, sourceText } from './words'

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

const Grant = ({ g }: { g: GrantRow }) => (
  <li>
    <Badge tone={roleTone(g.role)}>{roleName(g.role)}</Badge> for {reachText(g.repos)}, from{' '}
    {sourceText(g.source)}
  </li>
)

const SignOut = ({ u, self }: { u: UserRow; self: boolean }) => {
  const [asking, setAsking] = useState(false)
  const [revoke, revoking] = useRevokeSessionsMutation()
  const locked = useLocked()
  const who = nameOf(u)
  const problem = revoking.error ? toProblem(revoking.error) : null
  if (asking && !locked)
    return (
      <span className="ac-acts">
        <Button
          disabled={revoking.isLoading}
          onClick={() =>
            void revoke(u.login ? { login: u.login } : { sub: u.sub }).then(() => setAsking(false))
          }
        >
          {revoking.isLoading ? 'Signing out' : self ? 'Sign myself out' : 'Sign out now'}
        </Button>
        <Button variant="ghost" disabled={revoking.isLoading} onClick={() => setAsking(false)}>
          Keep
        </Button>
      </span>
    )
  const button = (
    <Button
      variant="ghost"
      disabled={locked !== ''}
      aria-label={`Sign ${who} out`}
      onClick={() => setAsking(true)}
    >
      Sign out
    </Button>
  )
  return (
    <span className="ac-acts">
      {problem ? (
        <span className="field-error" role="alert">
          {problem.detail || problem.title}
        </span>
      ) : null}
      {locked ? <Tip tip={locked}>{button}</Tip> : button}
    </span>
  )
}

type PersonProps = { u: UserRow; provider: string; self: boolean; now: number }

const Person = ({ u, provider, self, now }: PersonProps) => (
  <li>
    <div className="st-row ac-person">
      <div className="st-text">
        <span className="st-name">
          {nameOf(u)} {self ? <Badge tone="neutral">You</Badge> : null}
        </span>
        <span className="st-help">
          {[u.login && u.email ? u.email : '', provider, u.withoutGitHub ? 'no GitHub account' : '']
            .filter(Boolean)
            .join(', ')}
        </span>
      </div>
      {u.grants.length > 0 ? (
        <ul className="st-lines ac-grants">
          {u.grants.map((g) => (
            <Grant key={`${g.role} ${g.source}`} g={g} />
          ))}
        </ul>
      ) : (
        <span className="ac-grants">No role from a line, only what the policy allows</span>
      )}
      <span className="ac-since">
        {u.since ? (
          <>
            Signed in <RelativeTime at={u.since} now={now} />
          </>
        ) : null}
      </span>
      <SignOut u={u} self={self} />
    </div>
  </li>
)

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
