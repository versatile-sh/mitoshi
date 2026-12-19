import { useState, type ReactNode } from 'react'
import { href, integrationKeys, replaceHash, useRoute, type IntegrationKey } from '../../app/route'
import { useClipboard } from '../../lib/clipboard'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Button,
  Cell,
  Dialog,
  ErrorState,
  Icon,
  KeyValueList,
  Page,
  Skeleton,
  tabIds,
  Table,
  Tabs,
  Tip,
  type TabItem,
} from '../../ui'
import { useIntegrationsQuery } from './api'
import { BrandMark, SinkMark } from './Brand'
import { RunSources } from './Sources'
import { WebhookHealth } from './Webhooks'
import { deliverySummary, type IntegrationsDoc, type McpClient, type Snippet } from './read'
import { integrationCards, integrationLede, type IntegrationCard } from './summary'
import './integrations.css'
import { GuidedEmpty, docsAction, routeAction } from '../onboarding/empty'
import { MCP_COMMAND } from '../onboarding/snippets'

const POLL_MS = 5000

const Snippets = ({ snippets }: { snippets: Snippet[] }) => {
  const [id, setId] = useState(snippets[0]?.id ?? '')
  const [copied, copy] = useClipboard()
  const current = snippets.find((s) => s.id === id) ?? snippets[0]
  const tabs: TabItem<string>[] = snippets.map((s) => ({ value: s.id, label: s.label }))
  if (!current) return null
  const ids = tabIds('mcp-snippet', current.id)
  return (
    <div className="ig-snippets">
      <Tabs label="MCP client" base="mcp-snippet" value={current.id} tabs={tabs} onChange={setId} />
      <div role="tabpanel" id={ids.panel} aria-labelledby={ids.tab} className="ig-code-wrap">
        <p className="muted ig-where">{current.where}</p>
        <pre className="ig-code mono">
          <code>{current.text}</code>
        </pre>
        <Button variant="secondary" icon={copied ? 'check' : 'copy'} onClick={() => void copy(current.text)}>
          {copied ? 'Copied' : 'Copy'}
        </Button>
      </div>
    </div>
  )
}

const ago = (iso: string | null, now: number): string => (iso ? relative(iso, now) : 'never')

const Clients = ({ clients }: { clients: McpClient[] }) => {
  const now = useNow()
  if (clients.length === 0)
    return (
      <GuidedEmpty
        title="No client connected"
        why="A session appears here after its first message."
        action={{ kind: 'command', code: MCP_COMMAND, label: 'add the server to Claude Code' }}
      />
    )
  return (
    <Table>
      <thead>
        <tr>
          <th scope="col">Client</th>
          <th scope="col">Transport</th>
          <th scope="col">Connected</th>
          <th scope="col">Last tool call</th>
          <th scope="col" className="col-num">
            Calls
          </th>
          <th scope="col">State</th>
        </tr>
      </thead>
      <tbody>
        {clients.map((c) => (
          <tr key={c.id}>
            <td>
              <span className="ig-client">{c.name || 'Unnamed client'}</span>
              {c.version ? <span className="mono muted"> {c.version}</span> : null}
            </td>
            <td className="mono">{c.transport}</td>
            <td>{c.connectedAt ? <Tip tip={c.connectedAt}>{relative(c.connectedAt, now)}</Tip> : '–'}</td>
            <td>
              {c.lastTool ? <span className="mono">{c.lastTool}</span> : <span className="muted">none</span>}
              <span className="muted"> {c.lastTool ? ago(c.lastCallAt, now) : ''}</span>
            </td>
            <td className="col-num mono">{c.calls}</td>
            <td>
              <Badge tone={c.active ? 'ok' : 'neutral'}>{c.active ? 'Connected' : 'Closed'}</Badge>
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const Tools = ({ doc }: { doc: IntegrationsDoc }) => (
  <ul className="ig-tools">
    {doc.mcp.tools.map((t) => (
      <li key={t.name}>
        <span className="mono ig-tool">{t.name}</span>
        <span className="muted">{t.description}</span>
      </li>
    ))}
  </ul>
)

const Github = ({ doc }: { doc: IntegrationsDoc }) => {
  const g = doc.github
  return (
    <KeyValueList
      items={[
        {
          key: 'GitHub App',
          value: (
            <Badge tone={g.configured ? 'ok' : 'neutral'}>
              {g.configured ? 'Configured' : 'Not configured'}
            </Badge>
          ),
          hint: g.configured
            ? `App ${g.appId}, installation ${g.installationId}`
            : 'Team servers use an App; a local server uses your token.',
        },
        {
          key: 'Sign-in',
          value: <Badge tone={g.oauth ? 'ok' : 'neutral'}>{g.oauth ? 'OAuth on' : 'Off'}</Badge>,
        },
        {
          key: 'Webhook',
          value: (
            <Badge tone={g.webhookConfigured ? 'ok' : 'neutral'}>
              {g.webhookConfigured ? 'Receiving' : 'Not configured'}
            </Badge>
          ),
          hint: g.webhookConfigured ? deliverySummary(g.deliveries) : 'Only a team server receives webhooks.',
        },
      ]}
    />
  )
}

const Sinks = ({ doc }: { doc: IntegrationsDoc }) =>
  doc.sinks.length === 0 ? (
    <GuidedEmpty
      title="No sink configured"
      why="Add sinks in the configuration file to send findings to Slack or a webhook."
      action={routeAction({ name: 'sinks' }, 'Open the sink settings')}
    />
  ) : (
    <ul className="ig-sinks">
      {doc.sinks.map((s) => (
        <li key={s.id}>
          <span className="ig-sink-mark">
            <SinkMark kind={s.kind} />
          </span>
          <span className="mono ig-tool">{s.id}</span>
          <Badge tone="neutral">{s.kind}</Badge>
          <Badge tone={s.urlConfigured ? 'ok' : 'warn'}>
            {s.urlConfigured ? 'URL set' : 'URL variable empty'}
          </Badge>
          {s.signed ? <Badge tone="info">signed</Badge> : null}
          <span className="muted mono">{s.target || '–'}</span>
          <span className="muted">on {s.on.join(', ')}</span>
        </li>
      ))}
    </ul>
  )

const McpServer = ({ doc }: { doc: IntegrationsDoc }) => (
  <div className="ig-stack">
    <KeyValueList
      items={[
        {
          key: 'Stdio',
          value: doc.mcp.command,
          hint: 'The client starts this command; nothing listens on a port.',
        },
        {
          key: 'HTTP endpoint',
          value: <Badge tone="neutral">{doc.mcp.httpOffered ? 'Offered' : 'Not offered'}</Badge>,
          hint: 'Only the stdio transport exists today.',
        },
        {
          key: 'Connection list',
          value: (
            <Badge tone={doc.mcp.reporting ? 'ok' : 'warn'}>
              {doc.mcp.reporting ? 'Sessions report here' : 'Needs the ingest token'}
            </Badge>
          ),
          hint: 'Each mcp process tells this server about itself using the ingest token file.',
        },
      ]}
    />
    <Snippets snippets={doc.snippets} />
  </div>
)

const details: Record<IntegrationKey, (doc: IntegrationsDoc) => ReactNode> = {
  mcp: (doc) => <McpServer doc={doc} />,
  clients: (doc) => <Clients clients={doc.mcp.clients} />,
  tools: (doc) => <Tools doc={doc} />,
  github: (doc) => <Github doc={doc} />,
  sources: (doc) => (
    <div className="ig-stack">
      <WebhookHealth />
      <RunSources sources={doc.sources} />
    </div>
  ),
  sinks: (doc) => <Sinks doc={doc} />,
}

const Card = ({ card, onOpen }: { card: IntegrationCard; onOpen: (key: IntegrationKey) => void }) => (
  <button type="button" className="ig-card" aria-haspopup="dialog" onClick={() => onOpen(card.key)}>
    <span className="ig-card-icon">
      {card.brand ? <BrandMark brand={card.brand} /> : <Icon name={card.icon} />}
    </span>
    <span className="cell-title ig-card-title">{card.title}</span>
    <span className="ig-card-meta">
      <Badge tone={card.tone}>{card.status}</Badge>
      <span className="ig-card-line">{card.line}</span>
    </span>
    <Icon name="chevron-right" className="ig-card-go" />
  </button>
)

const Ghosts = () => (
  <ul className="ig-grid fill-grid" aria-busy="true">
    {integrationKeys.map((key) => (
      <li key={key}>
        <div className="ig-card is-ghost">
          <span className="ig-card-icon" />
          <Skeleton lines={2} />
        </div>
      </li>
    ))}
  </ul>
)

const openIntegration = (key: IntegrationKey | null): void =>
  replaceHash(
    href(
      key === null
        ? { name: 'settings', tab: 'integrations' }
        : { name: 'settings', tab: 'integrations', query: `open=${key}` },
    ),
  )

const Body = ({ doc, open }: { doc: IntegrationsDoc; open: IntegrationKey | undefined }) => {
  const [last, setLast] = useState<IntegrationKey | null>(open ?? null)
  if (open !== undefined && open !== last) setLast(open)
  const cards = integrationCards(doc)
  const shown = cards.find((c) => c.key === (open ?? last))
  return (
    <>
      <ul className="ig-grid fill-grid">
        {cards.map((c) => (
          <li key={c.key}>
            <Card card={c} onOpen={openIntegration} />
          </li>
        ))}
      </ul>
      {shown ? (
        <Dialog
          open={open !== undefined}
          onClose={() => openIntegration(null)}
          title={shown.title}
          size="wide"
        >
          <div className="ig-detail">
            <p className="ig-lede">{integrationLede[shown.key]}</p>
            {details[shown.key](doc)}
          </div>
        </Dialog>
      ) : null}
    </>
  )
}

const openOf = (query: string | undefined): IntegrationKey | undefined => {
  const v = new URLSearchParams(query ?? '').get('open')
  return integrationKeys.find((k) => k === v)
}

/** One summary card per integration (MCP, GitHub, run sources, sinks); a card opens its details in a sheet the URL names with `?open=`. */
export const IntegrationsPage = () => {
  const route = useRoute()
  const open = route.name === 'settings' ? openOf(route.query) : undefined
  const { data, isLoading, isError, error, refetch } = useIntegrationsQuery(undefined, {
    pollingInterval: POLL_MS,
  })
  return (
    <Page
      title="Integrations"
      subtitle="Agents, GitHub and notification channels that talk to this server."
      width="wide"
    >
      {isLoading ? (
        <Ghosts />
      ) : isError ? (
        <Cell title="Integrations">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      ) : data ? (
        <Body doc={data} open={open} />
      ) : (
        <GuidedEmpty
          title="Integrations unavailable"
          why="This server version does not expose its integrations."
          action={docsAction('CONFIG.md', 'Read the configuration reference')}
        />
      )}
    </Page>
  )
}
