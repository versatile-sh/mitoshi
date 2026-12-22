import { useState } from 'react'
import { useConfig } from '../../app/config'
import { absoluteTime } from '../../lib/format'
import { toProblem } from '../../lib/problem'
import { Button, ChipList, CopyButton, Meter } from '../../ui'
import { ApiTokens } from '../tokens/ApiTokens'
import { useRotateIngestTokenMutation } from './api'
import type { SettingsDoc } from './model'
import { Fact, Setting } from './Setting'
import { Group, Sheet } from './Sheet'

const LOW_REQUESTS = 100
const HIGH_SHARE = 80

const sourceText: Record<string, string> = {
  MITOSHI_TOKEN: 'The MITOSHI_TOKEN variable of the server',
  GH_TOKEN: 'The GH_TOKEN variable of the server',
  GITHUB_TOKEN: 'The GITHUB_TOKEN variable of the server',
  gh: 'The GitHub CLI (gh auth token)',
  app: 'The GitHub App of this server',
  none: 'None. Set MITOSHI_TOKEN, or run gh auth login on the machine of the server.',
}

const Requests = ({ left, limit }: { left: number; limit: number | null }) => {
  const used = limit ? 100 - (left / limit) * 100 : 0
  return (
    <span className="st-meter">
      <span>
        <span className="mono">{left.toLocaleString('en-US')}</span>
        {limit ? ` of ${limit.toLocaleString('en-US')} left this hour` : ' left this hour'}
      </span>
      {limit ? (
        <Meter
          value={used}
          label="Part of the limit already used"
          tone={left < LOW_REQUESTS ? 'danger' : used > HIGH_SHARE ? 'warn' : 'ok'}
        />
      ) : null}
    </span>
  )
}

const GitHub = ({ doc }: { doc: SettingsDoc }) => {
  const gh = doc.tokens.github
  return (
    <Group title="GitHub">
      <Fact
        id="github-token"
        label="Token this server reads GitHub with"
        help="Its value is never shown."
        note={
          gh.error ? (
            <span className="st-bad">{gh.error}</span>
          ) : gh.configured ? null : (
            'Without one, GitHub allows 60 requests an hour and no private repository.'
          )
        }
      >
        {sourceText[gh.source] ?? gh.source}
      </Fact>
      {gh.configured ? (
        <>
          <Fact label="What it may do" help="The scopes that GitHub reports for it.">
            {!gh.scopesKnown ? (
              'Not reported. Fine-grained tokens and GitHub Apps have permissions, not scopes.'
            ) : gh.scopes.length === 0 ? (
              'Public data only'
            ) : (
              <ChipList values={gh.scopes} />
            )}
          </Fact>
          <Fact
            label="Requests left"
            help="GitHub counts them by the hour."
            note={
              gh.rateResetAt && gh.rateRemaining !== null
                ? `Full again at ${absoluteTime(gh.rateResetAt).local}`
                : ''
            }
          >
            {gh.rateRemaining === null ? (
              'Not known yet'
            ) : (
              <Requests left={gh.rateRemaining} limit={gh.rateLimit} />
            )}
          </Fact>
        </>
      ) : null}
    </Group>
  )
}

const Sampler = ({ doc }: { doc: SettingsDoc }) => {
  const [rotate, state] = useRotateIngestTokenMutation()
  const [asking, setAsking] = useState(false)
  const [done, setDone] = useState(false)
  const { configured, path, canRotate } = doc.tokens.ingest
  const go = async () => {
    setAsking(false)
    setDone(!('error' in (await rotate())))
  }
  return (
    <Group title="Sampler">
      <Fact
        id="ingest-token"
        label="Token that samplers send with"
        help="Lets a sampler, or an MCP client, send measurements to this server."
        note={configured ? '' : 'It is written when the server starts with a sampler.'}
      >
        {path ? (
          <span className="st-copy">
            <span className="mono">{path}</span>
            <CopyButton text={path} subject="path" label={null} />
          </span>
        ) : configured ? (
          'Set in the configuration of the server'
        ) : (
          'None'
        )}
      </Fact>
      {configured ? (
        <Setting
          id="ingest-rotate"
          label="Replace the token"
          help="Writes a new one to the same file. A sampler reads the file again on its next call."
          {...(canRotate
            ? {}
            : { off: 'It comes from the configuration of the server, so it is replaced there.' })}
          aside={
            state.error ? (
              <span className="field-error" role="alert">
                {toProblem(state.error).detail || 'The token was not replaced.'}
              </span>
            ) : done ? (
              <span role="status">Replaced. The old one no longer works.</span>
            ) : asking ? (
              'The old one stops at once.'
            ) : null
          }
        >
          {asking ? (
            <>
              <Button variant="primary" onClick={() => void go()}>
                Replace now
              </Button>
              <Button variant="ghost" onClick={() => setAsking(false)}>
                Keep it
              </Button>
            </>
          ) : (
            <Button
              disabled={!doc.writable || !canRotate || state.isLoading}
              onClick={() => {
                setDone(false)
                setAsking(true)
              }}
            >
              {state.isLoading ? 'Replacing' : 'Replace'}
            </Button>
          )}
        </Setting>
      ) : null}
    </Group>
  )
}

/** The token that reads GitHub, the one that samplers use, and on a team server the tokens of the person. */
export const TokensTab = ({ doc }: { doc: SettingsDoc }) => {
  const { mode } = useConfig()
  return (
    <Sheet tab="tokens" locked={doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'}>
      <GitHub doc={doc} />
      <Sampler doc={doc} />
      {mode === 'server' ? (
        <ApiTokens />
      ) : (
        <Group title="API tokens">
          <Fact
            id="api-tokens"
            label="Tokens for scripts"
            help="They let a script read a team server as you."
          >
            None needed. On your own machine there is no account and no password.
          </Fact>
        </Group>
      )}
    </Sheet>
  )
}
