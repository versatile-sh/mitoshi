import { useState } from 'react'
import { relative } from '../../lib/format'
import { Badge, Button, ChipList, Table } from '../../ui'
import { lifeText, scopeLabel, statusTone } from './model'
import type { ApiToken } from './types'

export type TokenTableProps = {
  tokens: ApiToken[]
  now: number
  busy: boolean
  showOwner?: boolean
  onRevoke: (id: string) => void
}

/** Tokens with their scopes, limits, last use and remaining life; revoking asks once inline. */
export const TokenTable = ({ tokens, now, busy, showOwner = false, onRevoke }: TokenTableProps) => {
  const [asking, setAsking] = useState<string | null>(null)
  return (
    <Table sticky="wide">
      <thead>
        <tr>
          <th scope="col">Name</th>
          {showOwner ? <th scope="col">Owner</th> : null}
          <th scope="col">Scopes</th>
          <th scope="col">Repositories</th>
          <th scope="col">Last used</th>
          <th scope="col">Life</th>
          <th scope="col" />
        </tr>
      </thead>
      <tbody>
        {tokens.map((t) => (
          <tr key={t.id} className="tk-top">
            <td>
              {t.name}
              <span className="muted tk-hint mono"> …{t.hint}</span>
            </td>
            {showOwner ? (
              <td className="mono">{t.ownerKind === 'service' ? `sa:${t.owner}` : t.owner}</td>
            ) : null}
            <td>
              <ChipList values={t.scopes.map((s) => scopeLabel[s])} />
            </td>
            <td>{t.repos.length > 0 ? <ChipList values={t.repos} /> : <span className="muted">All</span>}</td>
            <td className="tk-nowrap">
              {t.lastUsedAt ? relative(t.lastUsedAt, now) : <span className="muted">Never</span>}
            </td>
            <td className="tk-nowrap">
              <Badge tone={statusTone[t.status]}>{lifeText(t, now)}</Badge>
            </td>
            <td className="tk-nowrap">
              {t.status !== 'active' ? null : asking === t.id ? (
                <>
                  <Button
                    variant="primary"
                    disabled={busy}
                    onClick={() => {
                      setAsking(null)
                      onRevoke(t.id)
                    }}
                  >
                    Revoke
                  </Button>
                  <Button variant="ghost" onClick={() => setAsking(null)}>
                    Keep
                  </Button>
                </>
              ) : (
                <Button
                  variant="ghost"
                  icon="x-circle"
                  aria-label={`Revoke ${t.name}`}
                  disabled={busy}
                  onClick={() => setAsking(t.id)}
                />
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
