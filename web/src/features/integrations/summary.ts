import type { IntegrationKey } from '../../app/route'
import type { IconName, Tone } from '../../ui'
import type { IntegrationsDoc, SourceState } from './read'

export type IntegrationCard = {
  key: IntegrationKey
  title: string
  icon: IconName
  tone: Tone
  status: string
  line: string
}

const count = (n: number, one: string, many = `${one}s`): string => `${n} ${n === 1 ? one : many}`

const mcp = (d: IntegrationsDoc): IntegrationCard => ({
  key: 'mcp',
  title: 'MCP server',
  icon: 'terminal',
  tone: d.mcp.reporting ? 'ok' : 'warn',
  status: d.mcp.reporting ? 'stdio ready' : 'Needs ingest token',
  line: d.mcp.command,
})

const clients = (d: IntegrationsDoc): IntegrationCard => {
  const active = d.mcp.clients.filter((c) => c.active).length
  const total = d.mcp.clients.length
  return {
    key: 'clients',
    title: 'Connected clients',
    icon: 'user',
    tone: active > 0 ? 'ok' : 'neutral',
    status: active > 0 ? `${active} active` : 'None active',
    line: total === 0 ? 'No session has reported yet' : `${count(total, 'session')} seen`,
  }
}

const tools = (d: IntegrationsDoc): IntegrationCard => ({
  key: 'tools',
  title: 'Tools',
  icon: 'sliders',
  tone: 'neutral',
  status: 'Read only',
  line: count(d.mcp.tools.length, 'tool'),
})

const github = (d: IntegrationsDoc): IntegrationCard => {
  const g = d.github
  const accepted = g.deliveries['accepted'] ?? 0
  const hook = !g.webhookConfigured
    ? 'Webhook not configured'
    : accepted > 0
      ? `Webhook receiving, ${accepted} accepted`
      : 'Webhook receiving, none yet'
  return {
    key: 'github',
    title: 'GitHub App and webhook',
    icon: 'branch',
    tone: g.configured ? 'ok' : 'neutral',
    status: g.configured ? 'Configured' : 'Not configured',
    line: hook,
  }
}

const activityLine = (d: IntegrationsDoc): string => {
  const n = (state: SourceState) => d.sources.filter((s) => s.state === state).length
  return [
    [n('active'), 'active'],
    [n('idle'), 'idle'],
    [n('no-actions'), 'without Actions'],
    [n('webhook'), 'on webhook'],
  ]
    .filter(([c]) => c !== 0)
    .map(([c, label]) => `${c} ${label}`)
    .join(' · ')
}

const sources = (d: IntegrationsDoc): IntegrationCard => {
  const total = d.sources.length
  const hooked = d.sources.filter((s) => s.state === 'webhook').length
  const active = d.sources.some((s) => s.state === 'active')
  const billed = d.sources.reduce((sum, s) => sum + s.billedPerHour, 0)
  const low = d.sources.some((s) => s.rateLimitLow)
  const base = { key: 'sources', title: 'Run data source', icon: 'refresh' } as const
  if (total === 0)
    return {
      ...base,
      tone: 'neutral',
      status: 'No repositories',
      line: 'Follow a repository to see its source',
    }
  const [tone, status] = low
    ? (['warn', 'Rate limit low'] as const)
    : hooked === total
      ? (['ok', 'Webhook'] as const)
      : ([active ? 'info' : 'neutral', activityLine(d)] as const)
  return {
    ...base,
    tone,
    status,
    line: `${count(total, 'repository', 'repositories')}, ${billed} billed calls/h`,
  }
}

const sinks = (d: IntegrationsDoc): IntegrationCard => {
  const base = { key: 'sinks', title: 'Notification sinks', icon: 'bell' } as const
  if (d.sinks.length === 0)
    return { ...base, tone: 'neutral', status: 'None', line: 'Findings are not sent anywhere' }
  const broken = d.sinks.some((s) => !s.urlConfigured)
  return {
    ...base,
    tone: broken ? 'warn' : 'ok',
    status: broken ? 'Needs a URL' : 'Ready',
    line: count(d.sinks.length, 'sink'),
  }
}

/** One summary card per integration, in the order the overview lists them: a status and the one number that matters. */
export const integrationCards = (d: IntegrationsDoc): IntegrationCard[] => [
  mcp(d),
  clients(d),
  tools(d),
  github(d),
  sources(d),
  sinks(d),
]

/** What each detail sheet says under its title: the sentence the panel tooltip used to carry. */
export const integrationLede: Record<IntegrationKey, string> = {
  mcp: 'Your coding agent talks to mitoshi over MCP and reads runs, findings and fix prompts.',
  clients: 'Sessions that reported in the last minutes; refreshed every few seconds.',
  tools: 'What a connected client may call. All of them read only.',
  github: 'How a team server learns about runs.',
  sources:
    'A repository with a healthy webhook is not polled except for a slow safety check; an active one is polled often, an idle one backs off, and one without Actions is only rechecked.',
  sinks: 'Where findings are delivered. URLs and secrets stay in environment variables.',
}
