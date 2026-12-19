import { asRecord, list, num, str, texts } from '../../model/read'
import { isPlainRecord } from '../../lib/record'

export type McpClient = {
  id: string
  name: string
  version: string
  protocol: string
  transport: string
  connectedAt: string
  lastCallAt: string | null
  lastTool: string
  calls: number
  active: boolean
}

export type McpTool = { name: string; description: string }

export type Snippet = { id: string; label: string; language: string; where: string; text: string }

export type SinkStatus = {
  id: string
  kind: string
  target: string
  on: string[]
  urlConfigured: boolean
  signed: boolean
}

export type SourceState = 'active' | 'webhook' | 'idle' | 'no-actions'

export type RunSource = {
  repo: string
  source: 'webhook' | 'polling'
  state: SourceState
  lastDelivery: string | null
  pollIntervalS: number | null
  callsPerHour: number
  billedPerHour: number
  conditionalPerHour: number
  cacheHitsPerHour: number
  rateLimitLow: boolean
}

export type IntegrationsDoc = {
  mode: string
  sources: RunSource[]
  mcp: { command: string; reporting: boolean; httpOffered: boolean; tools: McpTool[]; clients: McpClient[] }
  snippets: Snippet[]
  github: {
    configured: boolean
    appId: number
    installationId: number
    oauth: boolean
    webhookConfigured: boolean
    deliveries: Record<string, number>
  }
  sinks: SinkStatus[]
}

const readState = (state: unknown, source: unknown): SourceState => {
  if (state === 'active' || state === 'webhook' || state === 'idle' || state === 'no-actions') return state
  return source === 'webhook' ? 'webhook' : 'active'
}

/** Reads the `/api/integrations` body defensively; null when it is not an integrations document. */
export const readIntegrations = (raw: unknown): IntegrationsDoc | null => {
  if (!isPlainRecord(raw) || !isPlainRecord(raw['mcp'])) return null
  const mcp = asRecord(raw['mcp'])
  const stdio = asRecord(mcp['stdio'])
  const gh = asRecord(raw['github'])
  const hook = asRecord(gh['webhook'])
  const deliveries: Record<string, number> = {}
  for (const [k, v] of Object.entries(asRecord(hook['deliveries']))) deliveries[k] = num(v)
  return {
    mode: str(raw['mode']),
    sources: list(raw['sources']).map((r) => ({
      repo: str(r['repo']),
      source: r['source'] === 'webhook' ? 'webhook' : 'polling',
      state: readState(r['state'], r['source']),
      lastDelivery: str(r['last_delivery']) || null,
      pollIntervalS: typeof r['poll_interval_s'] === 'number' ? r['poll_interval_s'] : null,
      callsPerHour: num(r['api_calls_per_hour']),
      billedPerHour: num(r['billed_calls_per_hour']),
      conditionalPerHour: num(r['conditional_hits_per_hour']),
      cacheHitsPerHour: num(r['cache_hits_per_hour']),
      rateLimitLow: r['rate_limit_low'] === true,
    })),
    mcp: {
      command: str(stdio['command']) || 'mitoshi mcp',
      reporting: stdio['reporting'] === true,
      httpOffered: isPlainRecord(mcp['http']),
      tools: list(mcp['tools']).map((t) => ({ name: str(t['name']), description: str(t['description']) })),
      clients: list(mcp['clients']).map((c) => ({
        id: str(c['id']),
        name: str(c['name']),
        version: str(c['version']),
        protocol: str(c['protocol']),
        transport: str(c['transport']) || 'stdio',
        connectedAt: str(c['connected_at']),
        lastCallAt: str(c['last_call_at']) || null,
        lastTool: str(c['last_tool']),
        calls: num(c['calls']),
        active: c['active'] === true,
      })),
    },
    snippets: list(raw['snippets']).map((s) => ({
      id: str(s['id']),
      label: str(s['label']),
      language: str(s['language']),
      where: str(s['where']),
      text: str(s['text']),
    })),
    github: {
      configured: gh['configured'] === true,
      appId: num(gh['app_id']),
      installationId: num(gh['installation_id']),
      oauth: gh['oauth'] === true,
      webhookConfigured: hook['configured'] === true,
      deliveries,
    },
    sinks: list(raw['sinks']).map((s) => ({
      id: str(s['id']),
      kind: str(s['kind']),
      target: str(s['target']),
      on: texts(s['on']),
      urlConfigured: s['url_configured'] === true,
      signed: s['signed'] === true,
    })),
  }
}

/** Total webhook deliveries by outcome, accepted first, for one summary line. */
export const deliverySummary = (d: Record<string, number>): string => {
  const keys = Object.keys(d).toSorted((a, b) =>
    a === 'accepted' ? -1 : b === 'accepted' ? 1 : a.localeCompare(b),
  )
  return keys.length === 0
    ? 'No delivery yet'
    : keys.map((k) => `${d[k] ?? 0} ${k.replaceAll('_', ' ')}`).join(', ')
}
