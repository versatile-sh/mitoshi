import { useState } from 'react'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { Banner, Cell, ErrorState, Skeleton } from '../../ui'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { useCreateTokenMutation, useRevokeTokenMutation, useTokensQuery } from './api'
import { SecretNotice } from './SecretNotice'
import { TokenCreateForm } from './TokenCreateForm'
import { TokenTable } from './TokenTable'
import { toTokenWire } from './model'
import { unavailable } from './unavailable'
import type { TokenForm } from './types'
import './tokens.css'

/** Your own API tokens: create one with scopes, repository limits and an expiry, see its last use, revoke it. Hidden on a server without sign-in. */
export const ApiTokensCell = () => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useTokensQuery()
  const [create, creating] = useCreateTokenMutation()
  const [revoke, revoking] = useRevokeTokenMutation()
  const [secret, setSecret] = useState<{ name: string; value: string } | null>(null)
  const [failure, setFailure] = useState<string>('')
  if (isError && unavailable(error)) return null
  const onCreate = async (form: TokenForm): Promise<boolean> => {
    setFailure('')
    const res = await create(toTokenWire(form))
    if ('error' in res) {
      setFailure(toProblem(res.error).detail || 'The token could not be created.')
      return false
    }
    if (res.data) setSecret({ name: res.data.token.name, value: res.data.secret })
    return res.data !== null
  }
  const tokens = data?.tokens ?? []
  return (
    <Cell
      id="settings-api-tokens"
      title="API tokens"
      info="Personal access tokens for scripts and the CLI. A token can do what its scopes and your own role both allow, never more; it stops when you lose access."
      meta={data ? `${tokens.length} tokens` : undefined}
      metaReserve="00 tokens"
      data={tokens}
      span="full"
      size="flow"
      reason="The create form sits above the list, so the panel grows with the tokens."
    >
      {isLoading ? <Skeleton lines={4} /> : null}
      {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
      {data ? (
        <div className="tk-stack">
          {secret ? (
            <SecretNotice name={secret.name} secret={secret.value} onDone={() => setSecret(null)} />
          ) : null}
          {failure ? <Banner tone="danger">{failure}</Banner> : null}
          {revoking.isError ? (
            <Banner tone="danger">
              {toProblem(revoking.error).detail || 'The token could not be revoked.'}
            </Banner>
          ) : null}
          <TokenCreateForm limits={data.limits} busy={creating.isLoading} onCreate={onCreate} />
          {tokens.length === 0 ? (
            <GuidedEmpty
              title="No tokens"
              why="Create one to call the API from a script. It is shown once."
              action={docsAction('AUTH.md', 'Read how API tokens work', '#api-tokens')}
            />
          ) : (
            <TokenTable
              tokens={tokens}
              now={now}
              busy={revoking.isLoading}
              onRevoke={(id) => void revoke(id)}
            />
          )}
        </div>
      ) : null}
    </Cell>
  )
}
