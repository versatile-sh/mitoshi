import { useState } from 'react'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import { Badge, Banner, Button, Field, Input, KeyValueList } from '../../ui'
import '../bounded.css'
import { useSetupWebhookMutation, useVerifyWebhookMutation, useWebhooksQuery } from './api'
import {
  hookHint,
  resultLine,
  statusLabel,
  statusTone,
  type HookResult,
  type RepoHook,
  type WebhooksDoc,
} from './webhooks'

const POLL_MS = 10000

const Row = ({
  r,
  canManage,
  busy,
  onSetup,
  onVerify,
}: {
  r: RepoHook
  canManage: boolean
  busy: boolean
  onSetup: (repo: string) => void
  onVerify: (repo: string) => void
}) => (
  <>
    <Badge tone={statusTone[r.status]}>{statusLabel[r.status]}</Badge>
    {canManage ? (
      <>
        <Button variant="ghost" disabled={busy} onClick={() => onSetup(r.repo)}>
          {r.status === 'healthy' ? 'Re-register' : 'Set up'}
        </Button>
        <Button variant="ghost" disabled={busy} onClick={() => onVerify(r.repo)}>
          Verify
        </Button>
      </>
    ) : null}
  </>
)

const Body = ({ doc }: { doc: WebhooksDoc }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [callback, setCallback] = useState('')
  const [result, setResult] = useState<HookResult | null>(null)
  const [setup, setupState] = useSetupWebhookMutation()
  const [verify, verifyState] = useVerifyWebhookMutation()
  const busy = setupState.isLoading || verifyState.isLoading
  const error = setupState.isError ? setupState.error : verifyState.isError ? verifyState.error : null
  const needsUrl = doc.callbackUrl === ''
  const body = (scope: string, ping: boolean) => ({
    scope,
    ping,
    ...(callback.trim() ? { callback_url: callback.trim() } : {}),
  })
  const run = async (kind: 'setup' | 'verify', scope: string) => {
    const call = kind === 'setup' ? setup(body(scope, true)) : verify(body(scope, false))
    const res = await call.unwrap().catch(() => null)
    setResult(res)
  }
  return (
    <div className="ig-stack">
      <KeyValueList
        items={[
          {
            key: 'Endpoint',
            value: (
              <Badge tone={doc.configured ? 'ok' : 'neutral'}>
                {doc.configured ? 'Secret set' : 'No secret'}
              </Badge>
            ),
            hint: doc.configured
              ? `${doc.totals.accepted} accepted, ${doc.totals.rejected} not applied, ${doc.totals.mismatches} signature mismatches`
              : 'Set MITOSHI_WEBHOOK_SECRET (local) or the webhook secret (team) to receive deliveries.',
          },
          {
            key: 'Callback URL',
            value: doc.callbackUrl || 'not configured',
            hint: needsUrl
              ? 'Enter the public URL GitHub can reach, ending in /api/webhook.'
              : 'GitHub posts deliveries here, signed with the webhook secret.',
          },
        ]}
      />
      {doc.canManage && needsUrl ? (
        <Field label="Callback URL" hint="Used to register the webhook; it is not stored.">
          <Input
            mono
            value={callback}
            placeholder="https://mitoshi.example.com/api/webhook"
            onChange={(e) => setCallback(e.target.value)}
          />
        </Field>
      ) : null}
      {error ? <Banner tone="danger">{toProblem(error).title}</Banner> : null}
      {result ? (
        <Banner tone={result.found && result.active && result.missingEvents.length === 0 ? 'info' : 'warn'}>
          {resultLine(result)}
        </Banner>
      ) : null}
      <div className="bound-list">
        <KeyValueList
          items={doc.repos.map((r) => ({
            key: r.repo,
            code: true,
            value: (
              <Row
                r={r}
                canManage={doc.canManage && (!needsUrl || callback.trim() !== '')}
                busy={busy}
                onSetup={(repo) => void run('setup', repo)}
                onVerify={(repo) => void run('verify', repo)}
              />
            ),
            hint: hookHint(r, now),
          }))}
        />
      </div>
    </div>
  )
}

/** Webhook health per repository with admin actions to register or verify the GitHub webhook; polling falls back by itself when a webhook goes silent. */
export const WebhookHealth = () => {
  const { data } = useWebhooksQuery(undefined, { pollingInterval: POLL_MS })
  return data ? <Body doc={data} /> : null
}
