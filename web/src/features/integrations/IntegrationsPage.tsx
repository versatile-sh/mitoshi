import { useState } from 'react'
import { useClipboard } from '../../lib/clipboard'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Button, Cell, ErrorState, Page, Skeleton, tabIds, Table, Tabs, type TabItem } from '../../ui'
import { KeyValueList } from '../settings/KeyValue'
import { useIntegrationsQuery } from './api'
import { RunSources } from './Sources'
import { deliverySummary, type IntegrationsDoc, type McpClient, type Snippet } from './read'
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
            <td title={c.connectedAt}>{c.connectedAt ? relative(c.connectedAt, now) : '–'}</td>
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
          key: 'github app',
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
          key: 'sign-in',
          value: <Badge tone={g.oauth ? 'ok' : 'neutral'}>{g.oauth ? 'OAuth on' : 'Off'}</Badge>,
        },
        {
          key: 'webhook',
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

const Body = ({ doc }: { doc: IntegrationsDoc }) => (
  <div className="ig-grid">
    <Cell
      title="MCP server"
      info="Your coding agent talks to mitoshi over MCP and reads runs, findings and fix prompts."
      meta={<Badge tone="ok">stdio ready</Badge>}
    >
      <div className="ig-stack">
        <KeyValueList
          items={[
            {
              key: 'stdio',
              value: doc.mcp.command,
              hint: 'The client starts this command; nothing listens on a port.',
            },
            {
              key: 'http endpoint',
              value: <Badge tone="neutral">{doc.mcp.httpOffered ? 'Offered' : 'Not offered'}</Badge>,
              hint: 'Only the stdio transport exists today.',
            },
            {
              key: 'connection list',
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
    </Cell>
    <Cell
      title="Connected clients"
      info="Sessions that reported in the last minutes; refreshed every few seconds."
      meta={<span className="mono muted">{doc.mcp.clients.filter((c) => c.active).length} active</span>}
      scroll
    >
      <Clients clients={doc.mcp.clients} />
    </Cell>
    <Cell
      title="Tools"
      info="What a connected client may call. All of them read only."
      meta={<span className="mono muted">{doc.mcp.tools.length}</span>}
      scroll
    >
      <Tools doc={doc} />
    </Cell>
    <Cell title="GitHub App and webhook" info="How a team server learns about runs.">
      <Github doc={doc} />
    </Cell>
    <Cell
      title="Run data source"
      info="A repository with a healthy webhook is not polled except for a slow safety check; without one it is polled and backs off while idle."
      scroll
    >
      <RunSources sources={doc.sources} />
    </Cell>
    <Cell
      title="Notification sinks"
      info="Where findings are delivered. URLs and secrets stay in environment variables."
      scroll
    >
      <Sinks doc={doc} />
    </Cell>
  </div>
)

/** MCP server status, its live client list and copy-paste setup, plus the GitHub App, webhook and sink status. */
export const IntegrationsPage = () => {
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
        <Cell title="Loading">
          <Skeleton lines={6} />
        </Cell>
      ) : isError ? (
        <Cell title="Integrations">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      ) : data ? (
        <Body doc={data} />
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
