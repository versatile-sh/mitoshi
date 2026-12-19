import { useNow } from '../../lib/now'
import { isNotFound, toProblem } from '../../lib/problem'
import { Banner, Cell, ErrorState, Skeleton } from '../../ui'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { useAdminRevokeTokenMutation, useAdminTokensQuery } from './api'
import { TokenTable } from './TokenTable'
import { unavailable } from './unavailable'
import './tokens.css'

/** Every token of every person and service account, with last use and expiry; an admin can revoke any of them. */
export const AdminTokensCell = () => {
  const now = useNow(60_000)
  const { data, isLoading, isError, error, refetch } = useAdminTokensQuery()
  const [revoke, state] = useAdminRevokeTokenMutation()
  if (isError && (unavailable(error) || isNotFound(error))) return null
  const tokens = data?.tokens ?? []
  return (
    <Cell
      id="access-tokens"
      title="API tokens"
      info="Every personal and service account token, newest first. Revoking is immediate and audited; the secret is never stored."
      meta={data ? `${tokens.length} tokens` : undefined}
      metaReserve="00 tokens"
      data={tokens}
      span="full"
    >
      {isLoading ? <Skeleton lines={4} /> : null}
      {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
      {state.isError ? (
        <Banner tone="danger">{toProblem(state.error).detail || 'The token could not be revoked.'}</Banner>
      ) : null}
      {data && tokens.length === 0 ? (
        <GuidedEmpty
          title="No tokens"
          why="Nobody has created an API token yet."
          action={docsAction('AUTH.md', 'Read how API tokens work', '#api-tokens')}
        />
      ) : null}
      {tokens.length > 0 ? (
        <TokenTable
          tokens={tokens}
          now={now}
          busy={state.isLoading}
          showOwner
          onRevoke={(id) => void revoke(id)}
        />
      ) : null}
    </Cell>
  )
}
