import {
  secretFields,
  type AlertSink,
  type OwnSinkKind,
  type SecretField,
  type SecretPatch,
  type SinkPatch,
} from './types'

/** The secrets of each kind of sink, the ones it cannot do without first. */
export const kindSecrets: Record<OwnSinkKind, { field: SecretField; label: string; optional?: true }[]> = {
  slack: [{ field: 'url', label: 'Address of the incoming webhook' }],
  teams: [{ field: 'url', label: 'Address of the Workflows webhook' }],
  webhook: [
    { field: 'url', label: 'Address of your endpoint' },
    { field: 'secret', label: 'Secret that signs the body', optional: true },
  ],
  generic: [{ field: 'url', label: 'Address of your endpoint' }],
  incident_io: [
    { field: 'url', label: 'Address of the HTTP alert source' },
    { field: 'token', label: 'Token of the alert source' },
  ],
  pagerduty: [
    { field: 'routing_key', label: 'Integration key of the service' },
    { field: 'url', label: 'Another address, for a region', optional: true },
  ],
  opsgenie: [
    { field: 'token', label: 'API key' },
    { field: 'url', label: 'Another address, for a region', optional: true },
  ],
}

export const sinkEvents = [
  { event: 'failure', label: 'a run fails' },
  { event: 'regression', label: 'a run regresses' },
  { event: 'broken_test', label: 'a browser test breaks' },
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

/** The sink that the form describes; a secret that was not touched is left out, so it stays as it is. */
export const sinkOf = (d: SinkDraft): SinkPatch => ({
  type: d.type,
  on: [
    ...d.on,
    ...(d.severity ? [`finding:${d.severity}`] : []),
    ...(d.flaky.trim() ? [`flaky_rate:${d.flaky.trim()}`] : []),
  ],
  repos: d.repos
    .split(/[\s,]+/)
    .map((r) => r.trim())
    .filter(Boolean),
  ...Object.fromEntries(
    kindSecrets[d.type].flatMap(({ field }): [SecretField, SecretPatch][] => {
      const s = d.secrets[field]
      if (!s) return []
      if (s.value.trim()) return [[field, { value: s.value.trim() }]]
      return [[field, { env: s.env.trim() }]]
    }),
  ),
})

/** A name for a new sink that no sink has yet. */
export const freeName = (type: OwnSinkKind, taken: string[]): string => {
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
