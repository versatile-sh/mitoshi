import { useState } from 'react'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { ErrorState, SearchField, Skeleton } from '../../ui'
import { Group } from '../settings/Sheet'
import { useAdminRevokeTokenMutation, useAdminTokensQuery } from './api'
import { TokenTable } from './TokenTable'
import type { ApiToken } from './types'
import { unavailable } from './unavailable'
import './tokens.css'

const MINUTE_MS = 60_000
const SEARCH_FROM = 8

/** The tokens whose name, owner, ending or repositories hold every word of the search. */
export const tokensNamed = (tokens: readonly ApiToken[], query: string): ApiToken[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return tokens.filter((t) => {
    const all = [t.name, t.owner, t.hint, t.status, ...t.repos].join(' ').toLowerCase()
    return words.every((w) => all.includes(w))
  })
}

/** Every token of every person and service account, with its last use and its end; an administrator can revoke any of them. */
export const AllTokens = () => {
  const now = useNow(MINUTE_MS)
  const { data, isLoading, isError, error, refetch } = useAdminTokensQuery()
  const [revoke, revoking] = useAdminRevokeTokenMutation()
  const [query, setQuery] = useState('')
  if (isError && unavailable(error)) return null
  const tokens = data?.tokens ?? []
  const shown = tokensNamed(tokens, query)
  const count = plural(tokens.length, 'token')
  return (
    <Group
      id="all-tokens"
      title="Tokens of everyone"
      {...(data
        ? { note: query.trim() ? `${shown.length} of ${count}` : `${count}, of people and accounts` }
        : {})}
      {...(tokens.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label="Search the tokens"
                placeholder="Search by name or owner"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {revoking.error ? (
        <p className="st-row field-error" role="alert">
          {toProblem(revoking.error).detail || 'The token was not revoked.'}
        </p>
      ) : null}
      {!data ? (
        <div className="st-blank">
          {isLoading ? <Skeleton lines={3} /> : <ErrorState error={error} onRetry={() => void refetch()} />}
        </div>
      ) : shown.length === 0 ? (
        <p className="st-row muted">{tokens.length === 0 ? 'Nobody has a token.' : 'No token fits that.'}</p>
      ) : (
        <TokenTable
          tokens={shown}
          now={now}
          busy={revoking.isLoading}
          showOwner
          onRevoke={(id) => void revoke(id)}
        />
      )}
    </Group>
  )
}
