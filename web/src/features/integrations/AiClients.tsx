import { useState } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { CodeBlock, CopyButton, RelativeTime, RouteLink } from '../../ui'
import { Choice } from '../settings/Choice'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import type { IntegrationsDoc, McpClient, Snippet } from './read'

const HTTP = '-http'

const clientName = (s: Snippet): string => s.label.replace(/ \(HTTP\)$/, '')

const Connect = ({ snippets }: { snippets: Snippet[] }) => {
  const [id, setId] = useState('')
  const current = snippets.find((s) => s.id === id) ?? snippets[0]
  if (!current) return null
  return (
    <div>
      <Setting mine id="mcp" label="Connect a client" help="Choose yours, then give it what stands under it.">
        <Choice
          label="AI client"
          value={current.id}
          onSelect={setId}
          options={snippets.map((s) => ({
            value: s.id,
            text: s.id.endsWith(HTTP) ? `${clientName(s)}, over HTTP` : clientName(s),
            group: s.id.endsWith(HTTP) ? 'From any machine, with a token' : 'On this machine',
          }))}
        />
      </Setting>
      <div className="ig-snippet">
        <p className="st-fact-note">{current.where}.</p>
        <CodeBlock code={current.text} label={`the setup of ${clientName(current)}`} />
      </div>
    </div>
  )
}

const Client = ({ c, now }: { c: McpClient; now: number }) => (
  <li>
    <span className="ig-client">{c.name || 'A client without a name'}</span>{' '}
    {c.version ? <span className="mono muted">{c.version}</span> : null}
    <div className="st-fact-note">
      {c.active ? 'Connected' : 'Closed'}, {plural(c.calls, 'question')}
      {c.lastTool && c.lastCallAt ? (
        <>
          , the last <span className="mono">{c.lastTool}</span> <RelativeTime at={c.lastCallAt} now={now} />
        </>
      ) : null}
    </div>
  </li>
)

const Clients = ({ mcp }: { mcp: IntegrationsDoc['mcp'] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Fact id="clients" label="Clients that asked" help="A client shows here after its first question.">
      {mcp.clients.length > 0 ? (
        <ul className="st-lines ig-clients">
          {mcp.clients.map((c) => (
            <Client key={c.id} c={c} now={now} />
          ))}
        </ul>
      ) : mcp.reporting ? (
        'None since this server started.'
      ) : (
        <>
          This server cannot see its clients without a sampler token.{' '}
          <RouteLink
            className="goes"
            to={href({ name: 'settings', tab: 'tokens', query: 'at=ingest-token' })}
          >
            Open the sampler token
          </RouteLink>
        </>
      )}
    </Fact>
  )
}

const Tools = ({ tools }: { tools: IntegrationsDoc['mcp']['tools'] }) => {
  const [open, setOpen] = useState(false)
  return (
    <OpenRow
      id="tools"
      label="What a client may ask"
      help="All of it only reads. No client can change anything."
      open={open}
      onToggle={() => setOpen((was) => !was)}
      aside={plural(tools.length, 'question')}
    >
      <ul className="st-lines ig-tools">
        {tools.map((t) => (
          <li key={t.name}>
            <span className="mono">{t.name}</span>
            <span className="muted">{t.description}</span>
          </li>
        ))}
      </ul>
    </OpenRow>
  )
}

/** How a coding agent reaches Mitoshi, which ones did, and what they may ask. */
export const AiClients = ({ doc }: { doc: IntegrationsDoc }) => (
  <Group title="AI clients" note="A coding agent reads runs, findings and fix prompts here, over MCP.">
    <Connect snippets={doc.snippets} />
    {doc.mcp.address ? (
      <Fact id="mcp-address" label="Any other client" help="It starts the command, or opens the address.">
        <ul className="st-lines">
          {[doc.mcp.command, doc.mcp.address].map((text) => (
            <li key={text}>
              <span className="st-copy">
                <span className="mono">{text}</span>
                <CopyButton text={text} label={null} subject={text} />
              </span>
            </li>
          ))}
        </ul>
      </Fact>
    ) : null}
    <Clients mcp={doc.mcp} />
    <Tools tools={doc.mcp.tools} />
  </Group>
)
