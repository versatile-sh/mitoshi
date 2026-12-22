import { useState } from 'react'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { Button, ErrorState, Skeleton } from '../../ui'
import { Fact, Setting } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { useCreateTokenMutation, useRevokeTokenMutation, useTokensQuery } from './api'
import { toTokenWire } from './model'
import { NewToken } from './NewToken'
import { SecretNotice } from './SecretNotice'
import { TokenTable } from './TokenTable'
import type { TokenForm, TokenList } from './types'
import { unavailable } from './unavailable'

const MINUTE_MS = 60_000

type Secret = { name: string; value: string }

const Own = ({ tokens, limits }: TokenList) => {
  const now = useNow(MINUTE_MS)
  const [create, creating] = useCreateTokenMutation()
  const [revoke, revoking] = useRevokeTokenMutation()
  const [adding, setAdding] = useState(false)
  const [secret, setSecret] = useState<Secret | null>(null)
  const onCreate = async (form: TokenForm) => {
    const res = await create(toTokenWire(form))
    if ('error' in res || !res.data) return
    setSecret({ name: res.data.token.name, value: res.data.secret })
    setAdding(false)
  }
  const full = tokens.filter((t) => t.status === 'active').length >= limits.maxTokens
  return (
    <>
      <Setting
        id="api-tokens"
        label="New token"
        help="For a script or the command line. It is shown once, when you create it."
        {...(full
          ? { off: `You have ${limits.maxTokens}, the most this server allows. Revoke one first.` }
          : {})}
        aside={
          revoking.error ? (
            <span className="field-error" role="alert">
              {toProblem(revoking.error).detail || 'The token was not revoked.'}
            </span>
          ) : null
        }
      >
        <Button
          icon="plus"
          aria-expanded={adding}
          disabled={full}
          onClick={() => {
            creating.reset()
            setSecret(null)
            setAdding((was) => !was)
          }}
        >
          New token
        </Button>
      </Setting>
      {adding ? (
        <NewToken
          limits={limits}
          busy={creating.isLoading}
          problem={creating.error ? toProblem(creating.error).detail || 'The token was not created.' : ''}
          onCreate={(form) => void onCreate(form)}
          onCancel={() => setAdding(false)}
        />
      ) : null}
      {secret ? (
        <SecretNotice name={secret.name} secret={secret.value} onDone={() => setSecret(null)} />
      ) : null}
      {tokens.length === 0 ? (
        <p className="st-row muted">You have no token.</p>
      ) : (
        <TokenTable tokens={tokens} now={now} busy={revoking.isLoading} onRevoke={(id) => void revoke(id)} />
      )}
    </>
  )
}

/** The person's own API tokens: create one in place, see its last use, revoke it. */
export const ApiTokens = () => {
  const { data, isLoading, isError, error, refetch } = useTokensQuery()
  if (isError && unavailable(error))
    return (
      <Group title="Your API tokens">
        <Fact id="api-tokens" label="API tokens" help="For scripts and the command line.">
          This server gives out none.
        </Fact>
      </Group>
    )
  return (
    <Group title="Your API tokens" {...(data ? { note: plural(data.tokens.length, 'token') } : {})}>
      {data ? (
        <Own {...data} />
      ) : (
        <div className="st-blank">
          {isLoading ? <Skeleton lines={4} /> : <ErrorState error={error} onRetry={() => void refetch()} />}
        </div>
      )}
    </Group>
  )
}
