import {
  categories,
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
  http: 'Extension',
  webhook: 'Webhook',
  slack: 'Slack',
  teams: 'Microsoft Teams',
  generic: 'Generic JSON',
  incident_io: 'incident.io',
  pagerduty: 'PagerDuty',
  opsgenie: 'Opsgenie',
}

export const sinkBlurb: Record<SinkKind, string> = {
  http: 'A request that an extension describes.',
  webhook: 'A signed message to an endpoint of your own.',
  slack: 'A message in a channel.',
  teams: 'A card in a channel.',
  generic: 'A message without a signature to an endpoint of your own.',
  incident_io: 'An alert, resolved when the workflow is green again.',
  pagerduty: 'An incident, resolved when the workflow is green again.',
  opsgenie: 'An alert, closed when the workflow is green again.',
}

const findingText = (severity: string): string => {
  if (severity === '' || severity === 'info') return 'a finding is raised'
  if (severity === 'critical') return 'a critical finding is raised'
  return severity === 'high'
    ? 'a high or critical finding is raised'
    : `a finding of ${severity} or worse is raised`
}

const events: Record<string, (limit: string) => string> = {
  failure: () => 'a run fails',
  test: () => 'you send a test message',
  followed: () => 'a followed run ends',
  regression: () => 'a run gets slower',
  finding: findingText,
  broken_test: () => 'a browser test breaks',
  flaky_rate: (percent) => `the flaky rate goes above ${percent}%`,
}

/** What an event of a sink stands for, as the end of a sentence that starts with "when". */
export const eventLabel = (event: string): string => {
  const [kind = '', limit = ''] = event.split(':')
  return events[kind]?.(limit) ?? event
}

const either = new Intl.ListFormat('en', { style: 'long', type: 'disjunction' })

const shownRepos = 4

/** The repositories a sink is told about, the first ones by name and the rest as a number; none when it takes every repository. */
export const sinkRepos = (
  s: Pick<AlertSink, 'repos' | 'repos_hidden'>,
): { shown: string[]; more: number } => ({
  shown: s.repos.slice(0, shownRepos),
  more: Math.max(0, s.repos.length - shownRepos) + (s.repos_hidden ?? 0),
})

/** One line about a sink: what it is, when it sends, and about what when that is not everything. */
export const sinkLine = (s: Pick<AlertSink, 'kind' | 'on' | 'repos' | 'repos_hidden'>): string => {
  const when = s.on.length === 0 ? 'sends nothing yet' : `when ${either.format(s.on.map(eventLabel))}`
  const [first] = s.repos
  const more = s.repos.length + (s.repos_hidden ?? 0) - 1
  const about = first ? `, in ${first}${more > 0 ? ` and ${more} more` : ''}` : ''
  return `${sinkLabel[s.kind]}, ${when}${about}`
}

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
  return [{ value: 'yours', label: 'Yours', count: own }, ...cats]
}

export const stateLabel: Record<DetectorState, { text: string; tip: string }> = {
  active: { text: 'Active', tip: 'The detector runs on every analysed run.' },
  disabled: { text: 'Disabled', tip: 'Switched off in the settings.' },
  needs_samples: {
    text: 'Needs sampler',
    tip: 'This detector reads runner samples. It stays silent until the sampler step reports them.',
  },
}

export const unitText = (value: number, unit: string): string => {
  if (unit === '%' || unit === 's') return `${value}${unit}`
  if (unit === 'share') return `${Math.round(value * 1000) / 10}%`
  if (unit === 'x') return `${value}×`
  if (unit === 'usd') return `$${value}`
  return `${value} ${unit}`
}
