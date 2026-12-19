import { describe, expect, it } from 'vite-plus/test'
import { integrationKeys } from '../../app/route'
import type { IntegrationsDoc, RunSource, SinkStatus } from './read'
import { integrationCards, integrationLede } from './summary'

const source: RunSource = {
  repo: 'o/r',
  source: 'webhook',
  state: 'webhook',
  lastDelivery: null,
  pollIntervalS: 600,
  callsPerHour: 6,
  billedPerHour: 6,
  conditionalPerHour: 0,
  cacheHitsPerHour: 0,
  rateLimitLow: false,
}

const sink: SinkStatus = {
  id: 'slack',
  kind: 'slack',
  target: '',
  on: ['failure'],
  urlConfigured: true,
  signed: false,
}

const doc: IntegrationsDoc = {
  mode: 'team',
  sources: [source],
  mcp: {
    command: 'mitoshi mcp',
    reporting: true,
    httpOffered: false,
    tools: [{ name: 'list_runs', description: 'List runs.' }],
    clients: [
      {
        id: 'a',
        name: 'claude-code',
        version: '2.1',
        protocol: '2025',
        transport: 'stdio',
        connectedAt: '2026-12-18T10:00:00Z',
        lastCallAt: null,
        lastTool: '',
        calls: 0,
        active: true,
      },
    ],
  },
  snippets: [],
  github: {
    configured: true,
    appId: 1,
    installationId: 2,
    oauth: true,
    webhookConfigured: true,
    deliveries: { accepted: 68, bad_signature: 1 },
  },
  sinks: [sink],
}

const card = (d: IntegrationsDoc, key: (typeof integrationKeys)[number]) => {
  const found = integrationCards(d).find((c) => c.key === key)
  if (!found) throw new Error(`no card for ${key}`)
  return found
}

describe('integrationCards', () => {
  it('lists one card per detail sheet, in order', () => {
    expect(integrationCards(doc).map((c) => c.key)).toEqual([...integrationKeys])
    expect(Object.keys(integrationLede)).toEqual([...integrationKeys])
  })

  it('gives every card a title, a status and one line', () => {
    for (const c of integrationCards(doc)) {
      expect(c.title).not.toBe('')
      expect(c.status).not.toBe('')
      expect(c.line).not.toContain('\n')
    }
  })

  it('warns on an MCP server that cannot report its sessions', () => {
    expect(card(doc, 'mcp')).toMatchObject({ tone: 'ok', status: 'stdio ready', line: 'mitoshi mcp' })
    const quiet = { ...doc, mcp: { ...doc.mcp, reporting: false } }
    expect(card(quiet, 'mcp')).toMatchObject({ tone: 'warn', status: 'Needs ingest token' })
  })

  it('counts the active clients and the sessions seen', () => {
    expect(card(doc, 'clients')).toMatchObject({ tone: 'ok', status: '1 active', line: '1 session seen' })
    const none = { ...doc, mcp: { ...doc.mcp, clients: [] } }
    expect(card(none, 'clients')).toMatchObject({ tone: 'neutral', status: 'None active' })
  })

  it('reports the accepted webhook deliveries', () => {
    expect(card(doc, 'github')).toMatchObject({
      tone: 'ok',
      status: 'Configured',
      line: 'Webhook receiving, 68 accepted',
    })
    const bare = { ...doc, github: { ...doc.github, configured: false, webhookConfigured: false } }
    expect(card(bare, 'github')).toMatchObject({
      tone: 'neutral',
      status: 'Not configured',
      line: 'Webhook not configured',
    })
  })

  it('names the mode of the run sources and flags a low rate limit', () => {
    expect(card(doc, 'sources')).toMatchObject({
      tone: 'ok',
      status: 'Webhook',
      line: '1 repository, 6 billed calls/h',
    })
    const idle = { ...doc, sources: [{ ...source, source: 'polling' as const, state: 'idle' as const }] }
    expect(card(idle, 'sources')).toMatchObject({ tone: 'neutral', status: '1 idle' })
    const mixed = {
      ...doc,
      sources: [
        { ...source, source: 'polling' as const, state: 'active' as const },
        { ...source, repo: 'o/q', source: 'polling' as const, state: 'idle' as const },
        { ...source, repo: 'o/p', source: 'polling' as const, state: 'no-actions' as const },
      ],
    }
    expect(card(mixed, 'sources')).toMatchObject({
      tone: 'info',
      status: '1 active · 1 idle · 1 without Actions',
    })
    const low = { ...doc, sources: [{ ...source, rateLimitLow: true }] }
    expect(card(low, 'sources')).toMatchObject({ tone: 'warn', status: 'Rate limit low' })
    expect(card({ ...doc, sources: [] }, 'sources')).toMatchObject({ status: 'No repositories' })
  })

  it('flags a sink whose URL variable is empty', () => {
    expect(card(doc, 'sinks')).toMatchObject({ tone: 'ok', status: 'Ready', line: '1 sink' })
    const broken = { ...doc, sinks: [{ ...sink, urlConfigured: false }] }
    expect(card(broken, 'sinks')).toMatchObject({ tone: 'warn', status: 'Needs a URL' })
    expect(card({ ...doc, sinks: [] }, 'sinks')).toMatchObject({ status: 'None' })
  })
})
