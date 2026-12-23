import { useConfig } from '../../app/config'
import { hhmm, until } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { ChipList, CopyButton, Meter } from '../../ui'
import { NO_LIMIT, useRequestBudget } from '../fleet/requestBudget'
import { GuideLink } from '../help/GuideLink'
import { ApiTokens } from '../tokens/ApiTokens'
import { useRotateIngestTokenMutation } from './api'
import { AskRow, problemIn } from './AskFirst'
import type { SettingsDoc } from './model'
import { Fact } from './Setting'
import { Group, Sheet } from './Sheet'

const LOW_REQUESTS = 100
const LOW_SHARE = 20

const sourceText: Record<string, string> = {
  MITOSHI_TOKEN: 'The MITOSHI_TOKEN variable of the server',
  GH_TOKEN: 'The GH_TOKEN variable of the server',
  GITHUB_TOKEN: 'The GITHUB_TOKEN variable of the server',
  gh: 'The GitHub CLI (gh auth token)',
  app: 'The GitHub App of this server',
  none: 'None. Set MITOSHI_TOKEN, or run gh auth login on the machine of the server.',
}

/** The rights as GitHub names them on the page of a token and of an App. */
const rightName: Record<string, string> = {
  actions: 'Actions',
  administration: 'Administration',
  checks: 'Checks',
  contents: 'Contents',
  deployments: 'Deployments',
  organization_self_hosted_runners: 'Self-hosted runners',
  pull_requests: 'Pull requests',
}

type Github = SettingsDoc['tokens']['github']

const rightsOf = (gh: Github, worked: boolean): string[] =>
  gh.reads.filter((r) => r.worked === worked).map((r) => rightName[r.right] ?? r.right)

/** What the token may do: its scopes, or, where GitHub does not tell its rights, the ones that a read has shown. */
const Rights = ({ gh }: { gh: Github }) => {
  if (gh.scopesKnown)
    return (
      <Fact label="What it may do" help="The scopes that GitHub reports for it.">
        {gh.scopes.length === 0 ? 'Public data only' : <ChipList values={gh.scopes} />}
      </Fact>
    )
  const worked = rightsOf(gh, true)
  const refused = rightsOf(gh, false)
  return (
    <Fact
      label="What it may do"
      help="GitHub does not tell the rights of this kind of token. These are the ones whose reads worked since the server started."
      note={
        <>
          {refused.length > 0 ? `GitHub refused: ${refused.join(', ')}. ` : ''}
          <GuideLink slug="06-team-server" at="the-rights-of-the-app">
            What each right is for
          </GuideLink>
        </>
      }
    >
      {worked.join(', ') || 'Nothing was read with it yet'}
    </Fact>
  )
}

/** What GitHub still accepts this hour: the count of the menu, or, on a team server, whose menu has none, the one of the token check. */
const RequestsLeft = ({ gh }: { gh: Github }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { data } = useRequestBudget(useConfig().mode === 'server')
  if (data === NO_LIMIT || (!data && gh.noLimit)) {
    return (
      <Fact label="Requests left" help="This GitHub does not count them.">
        No limit
      </Fact>
    )
  }
  const left = data?.remaining ?? gh.rateRemaining
  const limit = data?.limit ?? gh.rateLimit
  const renews = data?.resetAt ?? gh.rateResetAt
  const share = left !== null && limit ? (left / limit) * 100 : null
  return (
    <Fact
      label="Requests left"
      help="GitHub counts them by the hour."
      note={
        left !== null && renews && Date.parse(renews) > now
          ? `All of them again at ${hhmm(new Date(renews))}, ${until(renews, now)}`
          : ''
      }
    >
      {left === null ? (
        'Not known yet'
      ) : (
        <span className="st-meter">
          <span>
            <span className="mono">{left.toLocaleString('en-US')}</span>
            {limit ? ` of ${limit.toLocaleString('en-US')}` : ' this hour'}
          </span>
          {share === null ? null : (
            <Meter
              value={share}
              label="Part of the limit that is left"
              tone={left < LOW_REQUESTS ? 'danger' : share < LOW_SHARE ? 'warn' : 'accent'}
            />
          )}
        </span>
      )}
    </Fact>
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
          <Rights gh={gh} />
          <RequestsLeft gh={gh} />
        </>
      ) : null}
    </Group>
  )
}

const Sampler = ({ doc }: { doc: SettingsDoc }) => {
  const [rotate] = useRotateIngestTokenMutation()
  const { configured, path, canRotate } = doc.tokens.ingest
  return (
    <Group title="Sampler">
      <Fact
        id="ingest-token"
        label="Token of the sampler"
        help="With it the sampler, or an AI client, may send measurements to this server."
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
        <AskRow
          id="ingest-rotate"
          label="Replace the token"
          help="Writes a new one to the same file. A sampler reads the file again on its next call."
          act="Replace"
          sure="Replace now"
          doing="Replacing"
          off={!canRotate}
          rest={
            canRotate
              ? 'The old one stops at once.'
              : 'It comes from the configuration of the server, so it is replaced there.'
          }
          done="Replaced. The old one no longer works."
          onDo={async () => problemIn(await rotate(), 'The token was not replaced.')}
        />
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
