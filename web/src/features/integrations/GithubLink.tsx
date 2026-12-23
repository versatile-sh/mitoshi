import { useConfig } from '../../app/config'
import { isOnDemand } from '../../app/refresh'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { Button, CopyButton, Input, RouteLink } from '../../ui'
import { openHelp } from '../help/helpStore'
import { Fact, Setting } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import type { IntegrationsDoc } from './read'
import type { WebhooksDoc } from './webhooks'

const App = ({ github }: { github: IntegrationsDoc['github'] }) => (
  <Fact id="github" label="GitHub App" help="What a team server signs in to GitHub with.">
    {github.configured ? (
      <>
        App <span className="mono">{github.appId}</span>, installation{' '}
        <span className="mono">{github.installationId}</span>
      </>
    ) : (
      <>
        None. This server reads GitHub with a token.{' '}
        <RouteLink className="goes" to={href({ name: 'settings', tab: 'tokens', query: 'at=github-token' })}>
          Open the GitHub token
        </RouteLink>
      </>
    )}
  </Fact>
)

const arrived = ({ accepted, rejected, mismatches }: WebhooksDoc['totals']): string => {
  if (accepted + rejected + mismatches === 0) return 'On. None has come since this server started.'
  const refused = [
    rejected > 0 ? `${rejected} had nothing this server needs` : '',
    mismatches > 0 ? `${mismatches} refused, signed with another secret` : '',
  ].filter(Boolean)
  return `On. ${plural(accepted, 'event')} taken${refused.length > 0 ? `, ${refused.join(', ')}` : ''}.`
}

const Events = ({ hooks }: { hooks: WebhooksDoc }) => {
  const onDemand = isOnDemand(useConfig())
  return (
    <Fact
      id="events"
      label="Events from GitHub"
      help="GitHub says at once that a run moved, and nobody has to ask for it."
      note={
        hooks.configured ? (
          hooks.canManage ? null : (
            'They are set up at GitHub, because this server has no token or App that may do it.'
          )
        ) : (
          <>
            To turn them on, give the server a secret in <span className="mono">MITOSHI_WEBHOOK_SECRET</span>{' '}
            and start it again.{' '}
            <Button
              variant="ghost"
              className="st-back"
              onClick={() => openHelp({ view: 'guide', guide: '22-data-sources' })}
            >
              Read how
            </Button>
          </>
        )
      }
    >
      {hooks.configured
        ? arrived(hooks.totals)
        : onDemand
          ? 'Off. GitHub is read when you open a page or refresh.'
          : 'Off. This server asks GitHub again and again instead, which uses requests.'}
    </Fact>
  )
}

export const CALLBACK = 'callback'

export type CallbackProps = { hooks: WebhooksDoc; value: string; onChange: (value: string) => void }

const Callback = ({ hooks, value, onChange }: CallbackProps) => {
  const field = 'callback-url'
  if (hooks.callbackUrl)
    return (
      <Fact id={CALLBACK} label="Address for GitHub" help="GitHub sends its events there.">
        <span className="st-copy">
          <span className="mono">{hooks.callbackUrl}</span>
          <CopyButton text={hooks.callbackUrl} label={null} subject="the address" />
        </span>
      </Fact>
    )
  return hooks.canManage ? (
    <Setting
      id={CALLBACK}
      label="Address for GitHub"
      help="Where GitHub reaches this server from outside. It is used below and not kept."
      htmlFor={field}
      aside="It ends in /api/webhook."
    >
      <Input
        mono
        id={field}
        value={value}
        placeholder="https://mitoshi.example.com/api/webhook"
        onChange={(e) => onChange(e.target.value)}
      />
    </Setting>
  ) : null
}

/** What ties this server to GitHub: the App it signs in with, and the events that GitHub sends. */
export const GithubLink = ({
  doc,
  hooks,
  address,
  onAddress,
}: {
  doc: IntegrationsDoc
  hooks: WebhooksDoc | null
  address: string
  onAddress: (value: string) => void
}) => (
  <Group title="GitHub">
    <App github={doc.github} />
    {hooks ? (
      <>
        <Events hooks={hooks} />
        <Callback hooks={hooks} value={address} onChange={onAddress} />
      </>
    ) : null}
  </Group>
)
