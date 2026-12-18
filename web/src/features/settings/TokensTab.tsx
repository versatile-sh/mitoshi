import { useState } from 'react'
import { useConfig } from '../../app/config'
import { useClipboard } from '../../lib/clipboard'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import type { AppConfig } from '../../model/types'
import { Badge, Banner, Button, Cell, Meter, Note } from '../../ui'
import { useIntegrationsQuery } from '../integrations/api'
import { RunSources } from '../integrations/Sources'
import { useRotateIngestTokenMutation } from './api'
import { KeyValueList, type KeyValueItem } from './KeyValue'
import type { SettingsDoc } from './model'

const sourceLabel: Record<string, string> = {
  MITOSHI_TOKEN: 'MITOSHI_TOKEN environment variable',
  GH_TOKEN: 'GH_TOKEN environment variable',
  GITHUB_TOKEN: 'GITHUB_TOKEN environment variable',
  gh: 'gh auth token (GitHub CLI)',
  app: 'GitHub App installation',
  none: 'No token',
}

const modeLabel: Record<AppConfig['mode'], string> = { local: 'Local', server: 'Team', demo: 'Demo' }

const sessionItems = (c: AppConfig): KeyValueItem[] => [
  { key: 'mode', value: <Badge tone={c.mode === 'demo' ? 'accent' : 'info'}>{modeLabel[c.mode]}</Badge> },
  { key: 'user', value: c.user ? c.user : <span className="muted">Not signed in</span> },
  { key: 'sampler', value: <Badge tone={c.sampler ? 'ok' : 'neutral'}>{c.sampler ? 'On' : 'Off'}</Badge> },
  ...(c.version ? [{ key: 'version', value: c.version }] : []),
]

const GitHubToken = ({ doc }: { doc: SettingsDoc }) => {
  const now = useNow()
  const gh = doc.tokens.github
  const used = gh.rateLimit && gh.rateRemaining !== null ? 100 - (gh.rateRemaining / gh.rateLimit) * 100 : 0
  const tone =
    gh.rateRemaining === null ? 'neutral' : gh.rateRemaining < 100 ? 'danger' : used > 80 ? 'warn' : 'ok'
  return (
    <Cell
      title="GitHub token"
      info="Where the token comes from and what GitHub says about it. The value is never shown."
    >
      <div className="st-stack">
        {gh.configured ? null : (
          <Banner tone="warn">
            No GitHub token found. Set <span className="mono">MITOSHI_TOKEN</span> or run{' '}
            <span className="mono">gh auth login</span>.
          </Banner>
        )}
        {gh.error ? <Banner tone="warn">{gh.error}</Banner> : null}
        <KeyValueList
          items={[
            {
              key: 'source',
              value: (
                <Badge tone={gh.configured ? 'ok' : 'warn'}>{sourceLabel[gh.source] ?? gh.source}</Badge>
              ),
            },
            {
              key: 'scopes',
              value: !gh.scopesKnown ? (
                <span className="muted">Not reported</span>
              ) : gh.scopes.length === 0 ? (
                <span className="muted">None</span>
              ) : (
                <span className="st-chips">
                  {gh.scopes.map((s) => (
                    <Badge key={s} tone="neutral">
                      {s}
                    </Badge>
                  ))}
                </span>
              ),
              hint: gh.scopesKnown ? '' : 'Fine-grained tokens and Apps report no scopes.',
            },
            {
              key: 'rate limit',
              value:
                gh.rateRemaining === null ? (
                  <span className="muted">Unknown</span>
                ) : (
                  <span className="st-rate">
                    <span className="mono">
                      {gh.rateRemaining} / {gh.rateLimit ?? '–'}
                    </span>
                    <Meter value={used} label="Rate limit used" tone={tone} />
                  </span>
                ),
              hint:
                gh.rateResetAt && gh.rateRemaining !== null
                  ? `Resets ${relative(gh.rateResetAt, now).replace(' ago', '') === 'just now' ? 'now' : `at ${new Date(gh.rateResetAt).toLocaleTimeString()}`}`
                  : '',
            },
          ]}
        />
      </div>
    </Cell>
  )
}

const IngestToken = ({ doc }: { doc: SettingsDoc }) => {
  const [copied, copy] = useClipboard()
  const [rotate, state] = useRotateIngestTokenMutation()
  const [confirm, setConfirm] = useState(false)
  const [done, setDone] = useState(false)
  const ingest = doc.tokens.ingest
  const go = async () => {
    setConfirm(false)
    const res = await rotate()
    setDone(!('error' in res))
  }
  return (
    <Cell
      title="Sampler ingest token"
      info="Lets a sampler or an MCP session send data to this server. Read from a private file; never shown."
    >
      <div className="st-stack">
        {state.error ? (
          <Banner tone="danger">{toProblem(state.error).detail || 'The token could not be rotated.'}</Banner>
        ) : null}
        {done ? (
          <Note icon="check">A new token is in the file. Samplers read it again on their next call.</Note>
        ) : null}
        <KeyValueList
          items={[
            {
              key: 'state',
              value: (
                <Badge tone={ingest.configured ? 'ok' : 'neutral'}>
                  {ingest.configured ? 'Configured' : 'Not configured'}
                </Badge>
              ),
            },
            { key: 'token file', value: ingest.path || <span className="muted">Not written</span> },
          ]}
        />
        <div className="st-actions">
          <Button
            variant="secondary"
            icon="copy"
            disabled={!ingest.path}
            onClick={() => void copy(ingest.path)}
          >
            {copied ? 'Copied' : 'Copy path'}
          </Button>
          {confirm ? (
            <>
              <span className="muted">Samplers using the old token stop until they re-read the file.</span>
              <Button variant="primary" disabled={state.isLoading} onClick={() => void go()}>
                Rotate now
              </Button>
              <Button variant="ghost" onClick={() => setConfirm(false)}>
                Cancel
              </Button>
            </>
          ) : (
            <Button
              variant="secondary"
              icon="refresh"
              disabled={!doc.writable || !ingest.canRotate}
              onClick={() => setConfirm(true)}
            >
              Rotate
            </Button>
          )}
        </div>
      </div>
    </Cell>
  )
}

export const TokensTab = ({ doc }: { doc: SettingsDoc }) => {
  const config = useConfig()
  const sources = useIntegrationsQuery().data?.sources
  return (
    <div className="st-cols">
      <div className="st-stack">
        <GitHubToken doc={doc} />
        <IngestToken doc={doc} />
        {sources ? (
          <Cell title="Run data source" info="Webhook or polling per repository, and the API calls it costs.">
            <RunSources sources={sources} />
          </Cell>
        ) : null}
      </div>
      <Cell title="Session" info="Who you are and how this dashboard is served.">
        <KeyValueList items={sessionItems(config)} />
      </Cell>
    </div>
  )
}
