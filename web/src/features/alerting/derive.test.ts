import { describe, expect, it } from 'vite-plus/test'
import {
  eventLabel,
  overrides,
  sectionAnchor,
  sectionOptions,
  sinkGroups,
  sinkRepos,
  tunable,
  unitText,
} from './derive'
import type { AlertDetector, AlertingView, AlertSink } from './types'

const detector = (over: Partial<AlertDetector> & { id: string }): AlertDetector => ({
  category: 'duration',
  title: over.id,
  summary: '',
  needs: [],
  state: 'active',
  enabled: true,
  params: [],
  min_saving_s: null,
  yaml: '',
  disable_yaml: '',
  ...over,
})

const sink = (over: Partial<AlertSink> & { id: string }): AlertSink => ({
  kind: 'webhook',
  target: '',
  on: ['failure'],
  repos: [],
  url_env: 'HOOK',
  summary: '',
  enabled: true,
  yaml: '',
  ...over,
})

const view = (over: Partial<AlertingView>): AlertingView => ({
  config_file: '',
  sampler: false,
  detectors: [],
  rules: [],
  external: [],
  sinks: [],
  ...over,
})

describe('sectionOptions', () => {
  it('lists only the categories that have detectors, then the user items', () => {
    const options = sectionOptions(
      view({
        detectors: [
          detector({ id: 'A', category: 'cache' }),
          detector({ id: 'B', category: 'duration' }),
          detector({ id: 'C', category: 'duration' }),
        ],
        rules: [
          {
            id: 'R',
            title: 't',
            severity: 'high',
            action: '',
            scope: 'job',
            when: [],
            enabled: true,
            yaml: '',
          },
        ],
        external: [{ id: 'E', program: 'x', enabled: true, yaml: '' }],
      }),
    )
    expect(options.map((o) => [o.value, o.count])).toEqual([
      ['duration', 2],
      ['cache', 1],
      ['yours', 2],
    ])
  })

  it('gives every section its own anchor', () => {
    expect(sectionAnchor('cache')).toBe('rules-cache')
    expect(sectionAnchor('yours')).toBe('rules-yours')
  })
})

describe('sinkGroups', () => {
  it('groups by kind in a fixed order and skips empty kinds', () => {
    const groups = sinkGroups([
      sink({ id: 'a', kind: 'slack' }),
      sink({ id: 'b', kind: 'webhook' }),
      sink({ id: 'c', kind: 'slack' }),
    ])
    expect(groups.map((g) => [g.kind, g.sinks.map((s) => s.id)])).toEqual([
      ['webhook', ['b']],
      ['slack', ['a', 'c']],
    ])
  })

  it('leaves out no kind the configuration accepts', () => {
    const kinds = ['webhook', 'slack', 'teams', 'generic', 'incident_io', 'pagerduty', 'opsgenie'] as const
    const groups = sinkGroups(kinds.map((kind) => sink({ id: kind, kind })))
    expect(groups.map((g) => g.kind)).toEqual(kinds)
  })
})

describe('sinkRepos', () => {
  it.each([
    [[], undefined, [], 0],
    [['a/x', 'b/*'], undefined, ['a/x', 'b/*'], 0],
    [['a/1', 'a/2', 'a/3', 'a/4', 'a/5', 'a/6'], undefined, ['a/1', 'a/2', 'a/3', 'a/4'], 2],
    [['a/x'], 3, ['a/x'], 3],
  ])('names the first of %j and counts the rest, %s of them hidden', (repos, hidden, shown, more) => {
    expect(sinkRepos(sink({ id: 'a', repos, ...(hidden ? { repos_hidden: hidden } : {}) }))).toEqual({
      shown,
      more,
    })
  })
})

describe('tunable and overrides', () => {
  const params = [{ key: 'ratio', value: 2, default: 1.25, overridden: true, unit: 'x', meaning: '' }]

  it('keeps detectors with a parameter or a savings floor', () => {
    const list = [
      detector({ id: 'A', params }),
      detector({ id: 'B' }),
      detector({ id: 'C', min_saving_s: 30 }),
    ]
    expect(tunable(list).map((d) => d.id)).toEqual(['A', 'C'])
  })

  it('counts the overridden parameters', () => {
    expect(overrides([detector({ id: 'A', params }), detector({ id: 'B' })])).toBe(1)
  })
})

describe('eventLabel', () => {
  it.each([
    ['failure', 'a run fails'],
    ['regression', 'a run regresses'],
    ['finding', 'a finding is raised'],
    ['finding:high', 'a high finding is raised'],
    ['broken_test', 'a browser test breaks'],
    ['flaky_rate:20', 'the flaky rate goes above 20%'],
    ['custom', 'custom'],
  ])('%s reads as %s', (event, want) => {
    expect(eventLabel(event)).toBe(want)
  })
})

describe('unitText', () => {
  it.each([
    [1.25, 'x', '1.25×'],
    [30, 's', '30s'],
    [25, '%', '25%'],
    [4, 'cores', '4 cores'],
    [5, 'usd', '$5'],
  ])('%s %s reads as %s', (value, unit, want) => {
    expect(unitText(value, unit)).toBe(want)
  })
})
