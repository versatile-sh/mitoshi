import { describe, expect, it } from 'vite-plus/test'
import { deliverySummary, readIntegrations } from './read'

describe('readIntegrations', () => {
  it('reads clients, tools, snippets and sinks', () => {
    const doc = readIntegrations({
      mode: 'local',
      mcp: {
        stdio: { command: 'mitoshi mcp', reporting: true },
        http: null,
        tools: [{ name: 'list_runs', description: 'List runs.' }, 5],
        clients: [
          {
            id: 'a',
            name: 'claude-code',
            version: '2.1',
            connected_at: '2026-12-18T10:00:00Z',
            last_call_at: '2026-12-18T10:05:00Z',
            last_tool: 'get_run',
            calls: 4,
            active: true,
          },
          { id: 'b', name: 'cursor' },
        ],
      },
      snippets: [
        {
          id: 'claude-code',
          label: 'Claude Code',
          language: 'bash',
          where: 'terminal',
          text: 'claude mcp add mitoshi -- mitoshi mcp',
        },
      ],
      github: {
        configured: false,
        oauth: true,
        webhook: { configured: true, deliveries: { accepted: 3, bad_signature: 1 } },
      },
      sinks: [
        {
          id: 'ops',
          kind: 'slack',
          target: 'hooks.slack.com',
          on: ['failure'],
          url_configured: false,
          signed: false,
        },
      ],
    })
    expect(doc?.mcp.httpOffered).toBe(false)
    expect(doc?.mcp.tools).toEqual([{ name: 'list_runs', description: 'List runs.' }])
    expect(doc?.mcp.clients[0]).toMatchObject({
      name: 'claude-code',
      calls: 4,
      active: true,
      lastTool: 'get_run',
    })
    expect(doc?.mcp.clients[1]).toMatchObject({ calls: 0, active: false, lastCallAt: null })
    expect(doc?.snippets[0]?.text).toContain('claude mcp add')
    expect(doc?.github.deliveries).toEqual({ accepted: 3, bad_signature: 1 })
    expect(doc?.sinks[0]?.urlConfigured).toBe(false)
  })

  it.each([[null], [{}], [{ mcp: 3 }]])('rejects %j', (input) => {
    expect(readIntegrations(input)).toBeNull()
  })
})

describe('deliverySummary', () => {
  it('puts accepted first', () => {
    expect(deliverySummary({ bad_signature: 1, accepted: 3 })).toBe('3 accepted, 1 bad signature')
    expect(deliverySummary({})).toBe('No delivery yet')
  })
})
