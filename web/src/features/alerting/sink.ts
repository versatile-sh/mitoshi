import { projectFile } from '../../lib/docs'
import {
  secretFields,
  type AlertingEdit,
  type AlertSink,
  type OwnSinkKind,
  type SecretField,
  type SecretPatch,
  type SinkPatch,
} from './types'

const docs = (at: string): string => projectFile(`docs/${at}`)

export type SinkSecret = { field: SecretField; label: string; help: string; optional?: true }

const region: SinkSecret = {
  field: 'url',
  label: 'Address of another region',
  help: 'Only for an account that is not in the usual region. Empty uses the usual address.',
  optional: true,
}

/** The secrets of each kind of sink and where a person finds them, the ones it cannot do without first. */
export const kindSecrets: Record<OwnSinkKind, SinkSecret[]> = {
  slack: [
    {
      field: 'url',
      label: 'Address of the incoming webhook',
      help: 'In Slack, add an incoming webhook to a channel and copy its address.',
    },
  ],
  teams: [
    {
      field: 'url',
      label: 'Address of the Workflows webhook',
      help: 'In the menu of the channel choose Workflows, then Send webhook alerts to a channel.',
    },
  ],
  webhook: [
    {
      field: 'url',
      label: 'Address of your endpoint',
      help: 'It gets a signed JSON message for each event.',
    },
    {
      field: 'secret',
      label: 'Secret that signs the messages',
      help: 'Your endpoint checks with it that a message comes from here.',
    },
  ],
  generic: [
    {
      field: 'url',
      label: 'Address of your endpoint',
      help: 'It gets a JSON message for each event, without a signature.',
    },
  ],
  incident_io: [
    { field: 'url', label: 'Address of the alert source', help: 'From an HTTP alert source in incident.io.' },
    { field: 'token', label: 'Token of the alert source', help: 'On the same page as its address.' },
  ],
  pagerduty: [
    {
      field: 'routing_key',
      label: 'Integration key of the service',
      help: 'From an Events API v2 integration of the service.',
    },
    region,
  ],
  opsgenie: [{ field: 'token', label: 'API key', help: 'From an API integration in Opsgenie.' }, region],
}

const incidents = { href: docs('EXPORT.md#incident-tools'), label: 'How incidents open and close' }

const messages = { href: docs('CONFIG.md#sinks'), label: 'What a message holds' }

/** Where the way to connect each kind is written down. */
export const kindGuide: Record<OwnSinkKind, { href: string; label: string }> = {
  slack: {
    href: 'https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/',
    label: 'How to add one in Slack',
  },
  teams: { href: docs('CONFIG.md#microsoft-teams'), label: 'How to add one in Teams' },
  webhook: messages,
  generic: messages,
  incident_io: incidents,
  pagerduty: incidents,
  opsgenie: incidents,
}

export const sinkEvents = [
  { event: 'failure', label: 'A run fails', hint: 'It failed or timed out.' },
  {
    event: 'regression',
    label: 'A run gets slower',
    hint: 'A job or a step took longer than in the runs before.',
  },
  {
    event: 'broken_test',
    label: 'A test breaks',
    hint: 'Twice in a row on the default branch.',
  },
] as const

/** How bad a finding has to be before a sink hears of it. */
export const findingLevels = [
  { value: '', text: 'Do not send' },
  { value: 'critical', text: 'Only critical ones' },
  { value: 'high', text: 'High or critical' },
  { value: 'medium', text: 'Medium or worse' },
  { value: 'low', text: 'Low or worse' },
  { value: 'info', text: 'Every finding' },
] as const

export type SinkDraft = {
  name: string
  type: OwnSinkKind
  on: string[]
  severity: string
  flaky: string
  repos: string
  secrets: Partial<Record<SecretField, { env: string; value: string }>>
}

/** The form of a sink, one for failures when there is none yet. */
export const sinkDraft = (s: AlertSink | undefined): SinkDraft => {
  const on = s?.on ?? ['failure']
  const limit = (kind: string) => on.find((e) => e === kind || e.startsWith(`${kind}:`))
  const finding = limit('finding')
  return {
    name: s?.id ?? '',
    type: s && s.kind !== 'http' ? s.kind : 'slack',
    on: on.filter((e) => sinkEvents.some((x) => x.event === e)),
    severity: finding === undefined ? '' : (finding.split(':')[1] ?? 'info'),
    flaky: limit('flaky_rate')?.split(':')[1] ?? '',
    repos: s?.repos.join('\n') ?? '',
    secrets: Object.fromEntries(
      secretFields.flatMap((f) => (s?.[f]?.env ? [[f, { env: s[f].env, value: '' }]] : [])),
    ),
  }
}

const reposOf = (text: string): string[] =>
  text
    .split(/[\s,]+/)
    .map((r) => r.trim())
    .filter(Boolean)

/** The sink that the form describes; a secret that was not touched is left out, so it stays as it is. */
export const sinkOf = (d: SinkDraft): SinkPatch => ({
  type: d.type,
  on: [
    ...d.on,
    ...(d.severity ? [`finding:${d.severity}`] : []),
    ...(d.flaky.trim() ? [`flaky_rate:${d.flaky.trim()}`] : []),
  ],
  repos: reposOf(d.repos),
  ...Object.fromEntries(
    kindSecrets[d.type].flatMap(({ field }): [SecretField, SecretPatch][] => {
      const s = d.secrets[field]
      if (!s) return []
      if (s.value.trim()) return [[field, { value: s.value.trim() }]]
      return [[field, { env: s.env.trim() }]]
    }),
  ),
})

const same = (a: readonly string[], b: readonly string[]): boolean =>
  a.length === b.length && a.every((x) => b.includes(x))

/** How many rows of the form hold something else than what is saved. */
export const sinkChanges = (now: SinkDraft, was: SinkDraft): number =>
  [
    now.type !== was.type,
    !same(now.on, was.on),
    now.severity !== was.severity,
    now.flaky.trim() !== was.flaky,
    !same(reposOf(now.repos), reposOf(was.repos)),
    ...kindSecrets[now.type].map(({ field }) => {
      const typed = now.secrets[field]
      return Boolean(typed?.value.trim()) || (typed?.env.trim() ?? '') !== (was.secrets[field]?.env ?? '')
    }),
  ].filter(Boolean).length

const sinkName = /^[a-z0-9][a-z0-9-]{0,39}$/
const repoName = /^[\w.-]+\/(?:[\w.-]+|\*)$/

/** What is wrong with the boxes of the form before the server sees them, by the box; `taken` are the names of the other sinks. */
export const sinkMistakes = (d: SinkDraft, taken: readonly string[]): Record<string, string> => {
  const name = d.name.trim()
  const flaky = d.flaky.trim()
  const strange = reposOf(d.repos).find((r) => !repoName.test(r))
  return {
    ...(name !== '' && !sinkName.test(name) ? { name: 'Small letters, digits and dashes, at most 40.' } : {}),
    ...(taken.includes(name) ? { name: 'There is a destination with this name.' } : {}),
    ...(flaky !== '' && !/^\d{1,2}$/.test(flaky) ? { flaky: 'A whole number from 0 to 99.' } : {}),
    ...(strange ? { repos: `${strange} is not owner/name or owner/*.` } : {}),
  }
}

/** The variable that holds the address, when the address is not pasted; the one of the secret is named after it. */
export const addressVariable = (d: SinkDraft, saved: AlertSink | undefined): string => {
  if (d.secrets.url?.value.trim()) return ''
  return d.secrets.url?.env.trim() || (saved?.kind === d.type ? (saved.url?.env ?? '') : '')
}

const has = (d: SinkDraft, saved: AlertSink | undefined, field: SecretField): boolean => {
  if (d.secrets[field]?.value.trim() || d.secrets[field]?.env.trim()) return true
  if (saved?.kind === d.type && (saved[field]?.env ?? saved[field]?.file)) return true
  return field === 'secret' && addressVariable(d, saved) !== ''
}

const inSentence = (label: string): string =>
  /^[A-Z]{2}/.test(label) ? label : label.charAt(0).toLowerCase() + label.slice(1)

/** What a sink still lacks before it can be saved, in words that say what to do; empty when nothing does. */
export const sinkLacks = (d: SinkDraft, saved: AlertSink | undefined, edit: AlertingEdit): string => {
  const secret = kindSecrets[d.type].find(({ field, optional }) => !optional && !has(d, saved, field))
  if (secret) return `${edit.paste ? 'Paste' : 'Choose a variable for'} the ${inSentence(secret.label)}`
  if (d.name.trim() === '') return 'Give it a name'
  return sinkOf(d).on.length === 0 ? 'Choose when it sends' : ''
}

/** What a secret is now and what an empty box does, said beside that box. */
export const secretNote = (
  secret: SinkSecret,
  d: SinkDraft,
  saved: AlertSink | undefined,
  edit: AlertingEdit,
): string => {
  const typed = d.secrets[secret.field]
  const empty = !typed?.value.trim() && (edit.paste || !typed?.env.trim())
  const at = edit.paste && saved?.kind === d.type ? saved[secret.field] : undefined
  if (empty && at?.env) return `Read from ${at.env}. Empty keeps it.`
  if (empty && at?.kept) return 'Kept on this server. Empty keeps it.'
  if (empty && at?.file) return `Read from ${at.file}. Empty keeps it.`
  if (empty && secret.field === 'secret') {
    const address = addressVariable(d, saved)
    if (address !== '') return `Empty reads it from ${address}_SECRET.`
    return edit.paste
      ? 'Needed, because the address is pasted: a long text that only you and your endpoint know.'
      : 'Empty reads it from the variable of the address, with _SECRET after its name.'
  }
  return edit.paste && !secret.optional ? 'Kept on this server only and never shown again.' : ''
}

/** A name for a new sink that no sink has yet. */
export const freeName = (type: OwnSinkKind, taken: readonly string[]): string => {
  const base = type.replaceAll('_', '-')
  if (!taken.includes(base)) return base
  for (let n = 2; ; n++) if (!taken.includes(`${base}-${n}`)) return `${base}-${n}`
}

/** The messages of the server for one sink, by the box they belong to. */
export const sinkErrors = (errors: Record<string, string>, name: string): Record<string, string> => {
  const prefix = `sinks.${name}`
  return Object.fromEntries(
    Object.entries(errors)
      .filter(([path]) => path === prefix || path.startsWith(`${prefix}.`) || path === 'sinks')
      .map(([path, message]) => [path.slice(prefix.length + 1) || 'sink', message]),
  )
}
