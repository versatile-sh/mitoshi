import type { RunSummary } from '../../model/types'
import type { Threshold } from '../settings/model'

export const categories = ['duration', 'sharding', 'cache', 'resources', 'failures', 'ops'] as const
export type Category = (typeof categories)[number]

export type DetectorState = 'active' | 'disabled' | 'needs_samples'

export type AlertDetector = {
  id: string
  category: Category
  title: string
  summary: string
  /** True for one that says something about every run and not only about those that stand out. */
  describes: boolean
  /** What it goes by when it has no number to set; empty for one that has. */
  fixed: string
  needs: string[]
  state: DetectorState
  enabled: boolean
  thresholds: Threshold[]
  yaml: string
  disable_yaml: string
}

export const ruleNumbers = ['duration_s', 'queue_s', 'pct_of_job', 'cpu_p95', 'mem_peak_pct'] as const
export type RuleNumber = (typeof ruleNumbers)[number]

/** The conditions of a rule as the configuration file writes them; every one that is set has to hold. */
export type RuleWhen = { step_name?: string; job_name?: string; conclusion?: string[] } & Partial<
  Record<RuleNumber, string>
>

export type RuleSpec = { id: string; title: string; when: RuleWhen; severity: string; action?: string }

export type AlertRule = {
  id: string
  title: string
  severity: string
  action: string
  scope: 'step' | 'job'
  when: string[]
  enabled: boolean
  extension?: string
  rule?: RuleSpec
  yaml: string
}

export type AlertExternal = {
  id: string
  program: string
  enabled: boolean
  extension?: string
  yaml?: string
}

export const sinkKinds = [
  'slack',
  'teams',
  'webhook',
  'generic',
  'incident_io',
  'pagerduty',
  'opsgenie',
] as const
/** The kinds that a person can write; a sink that an extension describes has the kind `http`. */
export type OwnSinkKind = (typeof sinkKinds)[number]
export type SinkKind = OwnSinkKind | 'http'

export const secretFields = ['url', 'secret', 'token', 'routing_key'] as const
export type SecretField = (typeof secretFields)[number]

/** Where a secret of a sink is read from: a variable, or a file whose value this server keeps. */
export type SecretRef = { env?: string; file?: string; kept?: boolean }

export type AlertSink = {
  id: string
  kind: SinkKind
  target: string
  on: string[]
  repos: string[]
  repos_hidden?: number
  url_env: string
  summary: string
  enabled: boolean
  problem?: string
  extension?: string
  yaml: string
} & Partial<Record<SecretField, SecretRef>>

export type AlertingEdit = {
  rules_reason?: string
  sinks_reason?: string
  paste: boolean
  variables: string[] | null
}

export type AlertingView = {
  config_file: string
  sampler: boolean
  edit?: AlertingEdit
  detectors: AlertDetector[]
  rules: AlertRule[]
  external: AlertExternal[]
  sinks: AlertSink[]
}

export type Delivery = {
  at: string
  sink: string
  type: string
  extension?: string
  event: string
  repo: string
  run_id: number
  attempt: number
  workflow?: string
  outcome: 'sent' | 'failed' | 'dropped'
  status: number
  tries: number
  ms: number
  error?: string
}

export type RecentAlerts = { since: string; deliveries: Delivery[] }

/** Findings of one detector in each of the last runs, the newest first; null where it could not judge the run. */
export type Counts = (number | null)[]

type EffectRuns = { runs: RunSummary[]; pending: number; failed: number; cut?: boolean }

export type Effect = EffectRuns & { detectors: Record<string, Counts> }

export type EffectExample = {
  run: number
  job_id?: number
  job?: string
  step?: string
  title: string
  severity: string
}

export type DraftEffect = EffectRuns & { now?: Counts; draft: Counts; examples: EffectExample[] }

export type AlertDraft =
  | { detector: string; thresholds: Record<string, number | null> }
  | { detector?: string; rule: Omit<RuleSpec, 'id'> & { id?: string } }

export type SecretPatch = { env?: string; value?: string }

export type SinkPatch = {
  type: OwnSinkKind
  on: string[]
  repos: string[]
} & Partial<Record<SecretField, SecretPatch>>
