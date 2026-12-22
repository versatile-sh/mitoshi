import { useState } from 'react'
import { Badge, Button, ChipList, RelativeTime, Table, Td } from '../../ui'
import { lifeText, scopeLabel, statusTone } from './model'
import type { ApiToken } from './types'

export type TokenTableProps = {
  tokens: ApiToken[]
  now: number
  busy: boolean
  showOwner?: boolean
  onRevoke: (id: string) => void
}

/** Tokens with what they may do, their repositories, last use and life; revoking asks once, in the row. */
export const TokenTable = ({ tokens, now, busy, showOwner = false, onRevoke }: TokenTableProps) => {
  const [asking, setAsking] = useState<string | null>(null)
  return (
    <Table label="API tokens" stack className={showOwner ? 'tk-table has-owner' : 'tk-table'}>
      <thead>
        <tr>
          <th scope="col">Name</th>
          {showOwner ? <th scope="col">Owner</th> : null}
          <th scope="col">May</th>
          <th scope="col">Repositories</th>
          <th scope="col">Last used</th>
          <th scope="col">Life</th>
          <th scope="col">
            <span className="visually-hidden">Revoke</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {tokens.map((t) => (
          <tr key={t.id}>
            <td className="col-main">
              {t.name} <span className="muted mono tk-hint">…{t.hint}</span>
            </td>
            {showOwner ? (
              <Td label="Owner">
                <span className="mono">{t.ownerKind === 'service' ? `sa:${t.owner}` : t.owner}</span>
              </Td>
            ) : null}
            <Td label="May">{t.scopes.map((s) => scopeLabel[s]).join(', ')}</Td>
            <Td label="Repositories">
              {t.repos.length > 0 ? <ChipList values={t.repos} /> : <span className="muted">All</span>}
            </Td>
            <Td label="Last used">
              {t.lastUsedAt ? (
                <RelativeTime at={t.lastUsedAt} now={now} />
              ) : (
                <span className="muted">Never</span>
              )}
            </Td>
            <Td label="Life">
              <Badge tone={statusTone[t.status]}>{lifeText(t, now)}</Badge>
            </Td>
            <td className="tk-acts">
              {t.status !== 'active' ? null : asking === t.id ? (
                <>
                  <Button
                    disabled={busy}
                    onClick={() => {
                      setAsking(null)
                      onRevoke(t.id)
                    }}
                  >
                    Revoke now
                  </Button>
                  <Button variant="ghost" onClick={() => setAsking(null)}>
                    Keep
                  </Button>
                </>
              ) : (
                <Button
                  variant="ghost"
                  aria-label={`Revoke ${t.name}`}
                  disabled={busy}
                  onClick={() => setAsking(t.id)}
                >
                  Revoke
                </Button>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
