import { describe, expect, it } from 'vite-plus/test'
import { eventLabel, sectionAnchor, sectionOptions, sinkLine, sinkRepos, unitText } from './derive'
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
  it('lists the items of the user, then only the categories that have detectors', () => {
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
      ['yours', 2],
      ['duration', 2],
      ['cache', 1],
    ])
  })

  it('gives every section its own anchor', () => {
    expect(sectionAnchor('cache')).toBe('rules-cache')
    expect(sectionAnchor('yours')).toBe('rules-yours')
  })
})

describe('sinkLine', () => {
  const lines: [Partial<AlertSink>, string][] = [
    [{}, 'Webhook, when a run fails'],
    [{ kind: 'slack', on: [] }, 'Slack, sends nothing yet'],
    [
      { on: ['failure', 'regression', 'flaky_rate:15'], repos: ['a/x'] },
      'Webhook, when a run fails, a run gets slower, or the flaky rate goes above 15%, in a/x',
    ],
    [{ repos: ['a/x', 'b/*'], repos_hidden: 3 }, 'Webhook, when a run fails, in a/x and 4 more'],
  ]

  it.each(lines)('%j reads as %s', (over, want) => {
    expect(sinkLine(sink({ id: 'a', ...over }))).toBe(want)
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

describe('eventLabel', () => {
  it.each([
    ['failure', 'a run fails'],
    ['regression', 'a run gets slower'],
    ['finding', 'a finding is raised'],
    ['finding:info', 'a finding is raised'],
    ['finding:medium', 'a finding of medium or worse is raised'],
    ['finding:high', 'a high or critical finding is raised'],
    ['finding:critical', 'a critical finding is raised'],
    ['broken_test', 'a browser test breaks'],
    ['flaky_rate:20', 'the flaky rate goes above 20%'],
    ['followed', 'a followed run ends'],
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
