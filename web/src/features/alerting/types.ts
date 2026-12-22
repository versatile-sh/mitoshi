export const categories = ['duration', 'sharding', 'cache', 'resources', 'failures', 'ops'] as const
export type Category = (typeof categories)[number]

export type DetectorState = 'active' | 'disabled' | 'needs_samples'

export type AlertParam = {
  key: string
  value: number
  default: number
  overridden: boolean
  unit: string
  meaning: string
}

export type AlertDetector = {
  id: string
  category: Category
  title: string
  summary: string
  needs: string[]
  state: DetectorState
  enabled: boolean
  params: AlertParam[]
  min_saving_s: number | null
  yaml: string
  disable_yaml: string
}

export type AlertRule = {
  id: string
  title: string
  severity: string
  action: string
  scope: 'step' | 'job'
  when: string[]
  enabled: boolean
  yaml: string
}

export type AlertExternal = {
  id: string
  program: string
  enabled: boolean
  yaml: string
}

export const sinkKinds = [
  'webhook',
  'slack',
  'teams',
  'generic',
  'incident_io',
  'pagerduty',
  'opsgenie',
] as const
export type SinkKind = (typeof sinkKinds)[number]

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
  yaml: string
}

export type AlertingView = {
  config_file: string
  sampler: boolean
  detectors: AlertDetector[]
  rules: AlertRule[]
  external: AlertExternal[]
  sinks: AlertSink[]
}
