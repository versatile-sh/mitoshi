import { Badge, RelativeTime } from '../../ui'
import { Reach } from '../access/Reach'
import { loginIn } from '../audit/names'
import { AskFirst } from '../settings/AskFirst'
import { lifeText, scopeLabel, statusTone } from './model'
import type { ApiToken } from './types'

export type TokenRowsProps = {
  label: string
  tokens: readonly ApiToken[]
  now: number
  showOwner?: boolean
  /** Revokes a token and answers with what went wrong, or with nothing. */
  onRevoke: (id: string) => Promise<string>
}

const ownerText = (t: ApiToken): string =>
  t.ownerKind === 'service' ? `Service account ${t.owner}` : loginIn(t.owner)

type RowProps = Pick<TokenRowsProps, 'now' | 'onRevoke'> & { t: ApiToken; showOwner: boolean }

const Row = ({ t, now, showOwner, onRevoke }: RowProps) => (
  <li>
    <div className="st-row is-who">
      <div className="st-text">
        <span className="st-name">
          {t.name} <span className="muted mono tk-hint">…{t.hint}</span>{' '}
          {t.status === 'active' ? null : <Badge tone={statusTone[t.status]}>{lifeText(t, now)}</Badge>}
        </span>
        {showOwner ? <span className="st-help">{ownerText(t)}</span> : null}
      </div>
      <span className="st-says">
        <span className="st-gives">
          {t.scopes.map((s) => (
            <Badge key={s} tone={s === 'admin' ? 'accent' : 'neutral'}>
              {scopeLabel[s]}
            </Badge>
          ))}
          <span>
            for <Reach repos={t.repos} />
          </span>
        </span>
      </span>
      <span className="st-when">
        <span>
          {t.lastUsedAt ? (
            <>
              Used <RelativeTime at={t.lastUsedAt} now={now} />
            </>
          ) : (
            'Never used'
          )}
        </span>
        {t.status === 'active' ? <span>{lifeText(t, now)}</span> : null}
      </span>
      {t.status === 'active' ? (
        <AskFirst
          label="Revoke"
          name={`Revoke ${t.name}`}
          sure="Revoke now"
          doing="Revoking"
          onDo={() => onRevoke(t.id)}
        />
      ) : null}
    </div>
  </li>
)

/** Tokens with what each may do and where, its last use and the time it has left; revoking asks once, in the row. */
export const TokenRows = ({ label, tokens, showOwner = false, ...rest }: TokenRowsProps) => (
  <ul className="st-list" aria-label={label}>
    {tokens.map((t) => (
      <Row key={t.id} t={t} showOwner={showOwner} {...rest} />
    ))}
  </ul>
)
