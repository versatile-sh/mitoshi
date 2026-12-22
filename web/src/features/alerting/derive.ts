import {
  categories,
  sinkKinds,
  type AlertDetector,
  type AlertingView,
  type AlertSink,
  type Category,
  type DetectorState,
  type SinkKind,
} from './types'

export const categoryLabel: Record<Category, string> = {
  duration: 'Duration',
  sharding: 'Sharding',
  cache: 'Cache',
  resources: 'Resources',
  failures: 'Failures',
  ops: 'Operations',
}

export const categoryBlurb: Record<Category, string> = {
  duration: 'Where a run spends its time: the critical path, slow steps, queue wait, setup and regressions.',
  sharding: 'Parallel jobs that wait on one slow shard, and work repeated across jobs.',
  cache: 'Cache steps that cost more than they save.',
  resources: 'Runners that sit idle or run out of CPU, memory or I/O. These need the sampler step.',
  failures:
    'Why a run failed, read from the job logs: tests, lint, build, infrastructure, network and secrets.',
  ops: 'Cost budgets and the health of webhooks and runners.',
}

export const sinkLabel: Record<SinkKind, string> = {
  webhook: 'Webhook',
  slack: 'Slack',
  teams: 'Microsoft Teams',
  generic: 'Generic JSON',
  incident_io: 'incident.io',
  pagerduty: 'PagerDuty',
  opsgenie: 'Opsgenie',
}

export const sinkBlurb: Record<SinkKind, string> = {
  webhook: 'Signed JSON posted to your endpoint, verifiable with a shared secret.',
  slack: 'A message posted to a Slack incoming webhook.',
  teams: 'A card posted to a channel through a webhook of the Workflows app.',
  generic: 'Unsigned JSON posted to your endpoint.',
  incident_io: 'An alert that is resolved when the workflow is green again.',
  pagerduty: 'An event that is resolved when the workflow is green again.',
  opsgenie: 'An alert that is closed when the workflow is green again.',
}

const events: Record<string, (limit: string) => string> = {
  failure: () => 'a run fails',
  regression: () => 'a run regresses',
  finding: (severity) => (severity ? `a ${severity} finding is raised` : 'a finding is raised'),
  broken_test: () => 'a browser test breaks',
  flaky_rate: (percent) => `the flaky rate goes above ${percent}%`,
}

export const eventLabel = (event: string): string => {
  const [kind = '', limit = ''] = event.split(':')
  return events[kind]?.(limit) ?? event
}

const shownRepos = 4

/** The repositories a sink is told about, the first ones by name and the rest as a number; none when it takes every repository. */
export const sinkRepos = (
  s: Pick<AlertSink, 'repos' | 'repos_hidden'>,
): { shown: string[]; more: number } => ({
  shown: s.repos.slice(0, shownRepos),
  more: Math.max(0, s.repos.length - shownRepos) + (s.repos_hidden ?? 0),
})

export type RuleSection = Category | 'yours'

export type SectionOption = { value: RuleSection; label: string; count: number }

export const inCategory = (detectors: AlertDetector[], category: Category): AlertDetector[] =>
  detectors.filter((d) => d.category === category)

export const sectionAnchor = (section: RuleSection): string => `rules-${section}`

/** The segments of the Rules tab, one per section of the list: each category that has detectors, then the user's own items. */
export const sectionOptions = (view: AlertingView): SectionOption[] => {
  const own = view.rules.length + view.external.length
  const cats = categories
    .map((c) => ({ value: c, label: categoryLabel[c], count: inCategory(view.detectors, c).length }))
    .filter((o) => o.count > 0)
  return [...cats, { value: 'yours', label: 'Yours', count: own }]
}

/** The sinks grouped by kind in a fixed order; kinds with no sink are left out. */
export const sinkGroups = (sinks: AlertSink[]): { kind: SinkKind; sinks: AlertSink[] }[] =>
  sinkKinds
    .map((kind) => ({ kind, sinks: sinks.filter((s) => s.kind === kind) }))
    .filter((g) => g.sinks.length > 0)

/** The detectors that have at least one number to tune. */
export const tunable = (detectors: AlertDetector[]): AlertDetector[] =>
  detectors.filter((d) => d.params.length > 0 || d.min_saving_s !== null)

export const overrides = (detectors: AlertDetector[]): number =>
  detectors.reduce((n, d) => n + d.params.filter((p) => p.overridden).length, 0)

export const stateLabel: Record<DetectorState, { text: string; tip: string }> = {
  active: { text: 'Active', tip: 'The detector runs on every analysed run.' },
  disabled: { text: 'Disabled', tip: 'Turned off by the disable list of mitoshi.yaml.' },
  needs_samples: {
    text: 'Needs sampler',
    tip: 'This detector reads runner samples. It stays silent until the sampler step reports them.',
  },
}

export const unitText = (value: number, unit: string): string => {
  if (unit === '%' || unit === 's') return `${value}${unit}`
  if (unit === 'x') return `${value}×`
  if (unit === 'usd') return `$${value}`
  return `${value} ${unit}`
}
