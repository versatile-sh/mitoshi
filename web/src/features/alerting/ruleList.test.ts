import { describe, expect, it } from 'vite-plus/test'
import { readAlerting } from './api'
import { entryGroups, findEntries, switchOf } from './ruleList'
import type { AlertDetector, AlertingView, AlertRule } from './types'

const detector = (over: Partial<AlertDetector> & { id: string }): AlertDetector => ({
  category: 'duration',
  title: over.id,
  summary: '',
  describes: false,
  fixed: '',
  needs: [],
  state: 'active',
  enabled: true,
  thresholds: [],
  yaml: '',
  disable_yaml: '',
  ...over,
})

const rule = (over: Partial<AlertRule> & { id: string }): AlertRule => ({
  title: over.id,
  severity: 'high',
  action: '',
  scope: 'job',
  when: [],
  enabled: true,
  yaml: '',
  ...over,
})

const view: AlertingView = {
  config_file: '',
  sampler: false,
  detectors: [
    detector({ id: 'CAC001', category: 'cache', title: 'Cache miss' }),
    detector({
      id: 'PAR001',
      title: 'Uneven split',
      summary: 'Flags parallel shards that run far longer',
    }),
  ],
  rules: [
    rule({ id: 'ORG001', title: 'Slow build', when: ['job_name: build'] }),
    rule({ id: 'x:Y1', extension: 'x' }),
  ],
  external: [{ id: 'CHECK', program: 'check.py', enabled: true, yaml: '' }],
  sinks: [],
}

const shown = (query: string) =>
  findEntries(entryGroups(view), query).map((g) => [g.title].concat(g.entries.map((e) => e.id)))

const read = (detectors: unknown) => readAlerting(Object.assign({}, view, { detectors })).detectors[0]

describe('the list of what raises a finding', () => {
  it('starts with the rules of this server, then what others bring, then the detectors by category', () => {
    expect(shown('')).toEqual([
      ['Your rules', 'ORG001'],
      ['From extensions and programs', 'x:Y1', 'CHECK'],
      ['Duration', 'PAR001'],
      ['Cache', 'CAC001'],
    ])
  })

  it('has a place for the first rule of this server, and no other empty heading', () => {
    expect(entryGroups({ ...view, rules: [], external: [], detectors: [] })).toEqual([
      { title: 'Your rules', entries: [] },
    ])
  })

  it('finds by name, id, heading, description and condition, every word of it', () => {
    expect(shown('shard')).toEqual([['Duration', 'PAR001']])
    expect(shown('cac001')).toEqual([['Cache', 'CAC001']])
    expect(shown('duration longer')).toEqual([['Duration', 'PAR001']])
    expect(shown('job_name')).toEqual([['Your rules', 'ORG001']])
    expect(shown('shard miss')).toEqual([])
  })
})

describe('readAlerting', () => {
  it('reads the thresholds of a detector as the settings have them', () => {
    expect(read([{ id: 'A', thresholds: [{ key: 'ratio', value: 2 }] }])?.thresholds[0]).toMatchObject({
      key: 'ratio',
      value: 2,
    })
  })

  it('reads a detector that names none', () => {
    expect(read([{ id: 'A' }])).toMatchObject({ describes: false, thresholds: [] })
  })
})

describe('switchOf', () => {
  const [first, other] = [
    { id: 'PAR001', enabled: true },
    { id: 'CAC001', enabled: true },
  ]
  const turned = { id: 'PAR001', on: false }

  it('stands as it was turned while that is saved, and no other switch moves', () => {
    expect(switchOf(first, turned, '')).toEqual({ on: false, refusal: '' })
    expect(switchOf(other, turned, '')).toEqual({ on: true, refusal: '' })
  })

  it('goes back when the server refuses, and says why in its own row alone', () => {
    const refused = { ...turned, refused: true }
    expect(switchOf(first, refused, 'Somebody else was faster.')).toEqual({
      on: true,
      refusal: 'Somebody else was faster.',
    })
    expect(switchOf(first, refused, '').refusal).toBe('The switch was not saved. Try again.')
    expect(switchOf(other, refused, 'Somebody else was faster.').refusal).toBe('')
  })
})
