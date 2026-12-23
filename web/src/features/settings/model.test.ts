import { describe, expect, it } from 'vite-plus/test'
import {
  detectorPatch,
  fieldErrors,
  parseNumber,
  readSettings,
  shownThresholds,
  shownValue,
  thresholdError,
  thresholdText,
  typedValue,
  type SettingsDoc,
  type Threshold,
} from './model'

const threshold = {
  key: 'ratio',
  value: 1.25,
  default: 1.25,
  min: 1,
  max: 1000,
  min_open: false,
  integer: false,
  custom: false,
}

const body = {
  mode: 'local',
  writable: true,
  file: '/home/u/.config/mitoshi/mitoshi.yaml',
  file_exists: false,
  general: {
    repos: ['o/r', 7],
    can_follow: true,
    polling: { fast_s: 3, slow_s: 15, max_s: 3600 },
    history_runs: { value: 10, default: 10, min: 1, max: 100 },
  },
  detectors: [
    {
      id: 'PAR001',
      name: 'Uneven split',
      enabled: true,
      thresholds: [threshold, { ...threshold, key: 'gap_s', value: 40, default: 30, custom: true }],
    },
    { id: 'REG001', name: 'Regression', enabled: false, thresholds: [] },
  ],
  data: {
    store: { kind: 'file', path: '/tmp/s' },
    retention: null,
    caches: [{ name: 'Runs', entries: 2, ttl_s: 10 }],
  },
  tokens: {
    github: {
      source: 'GH_TOKEN',
      configured: true,
      scopes: ['repo'],
      scopes_known: true,
      rate_remaining: 4000,
      rate_limit: 5000,
      rate_reset_at: '2026-12-18T10:00:00Z',
    },
    ingest: { configured: true, path: '/run/mitoshi/ingest-token', can_rotate: true },
  },
}

const githubTokenOf = (github: object) => readSettings({ ...body, tokens: { github } })?.tokens.github

describe('readSettings', () => {
  it('reads a full document', () => {
    const doc = readSettings(body)
    expect(doc?.general.repos).toEqual(['o/r'])
    expect(doc?.general.polling).toEqual({ fastS: 3, slowS: 15, maxS: 3600 })
    expect(doc?.detectors[0]?.thresholds[1]).toMatchObject({ key: 'gap_s', value: 40, custom: true })
    expect(doc?.detectors[1]?.enabled).toBe(false)
    expect(doc?.tokens.github).toMatchObject({ source: 'GH_TOKEN', rateRemaining: 4000, scopes: ['repo'] })
    expect(doc?.data.retention).toBeNull()
  })

  it('tells a GitHub without a limit from one whose limit is not known', () => {
    const none = { rate_remaining: null, rate_limit: null, rate_reset_at: null }
    expect(githubTokenOf({ ...none, no_limit: true })).toMatchObject({ rateRemaining: null, noLimit: true })
    expect(githubTokenOf(none)).toMatchObject({ rateRemaining: null, noLimit: false })
  })

  it('reads the retention block', () => {
    const doc = readSettings({
      ...body,
      ...body,
      data: {
        ...body.data,
        retention: {
          runs_days: 365,
          samples_days: 30,
          logs_days: 7,
          audit_days: -1,
          e2e_days: 90,
          enforced: true,
        },
      },
    })
    expect(doc?.data.retention).toEqual({
      runsDays: 365,
      samplesDays: 30,
      logsDays: 7,
      auditDays: -1,
      e2eDays: 90,
      enforced: true,
    })
  })

  it.each([[null], [[]], [{}], [{ general: {} }], [{ general: {}, detectors: 'x' }]])(
    'rejects %j',
    (input) => {
      expect(readSettings(input)).toBeNull()
    },
  )
})

describe('the state of the configuration file', () => {
  it('reads what waits for a start, what a flag replaces and what is wrong', () => {
    const c = readSettings({
      ...body,
      config: {
        file: '/etc/mitoshi.yaml',
        loaded_at: '2026-01-15T10:00:00Z',
        restart: [{ key: 'polling.sync', why: 'it starts the reader' }],
        flags: [{ key: 'repos', flag: '--repo' }],
        errors: [{ line: 7, message: 'unknown key' }],
      },
    })?.config
    expect(c?.restart).toEqual([{ key: 'polling.sync', why: 'it starts the reader' }])
    expect(c?.flags).toEqual([{ key: 'repos', flag: '--repo' }])
    expect(c?.errors).toEqual([{ line: 7, message: 'unknown key' }])
    expect(readSettings(body)?.config).toEqual({
      file: '',
      digest: '',
      loadedAt: '',
      changed: [],
      restart: [],
      flags: [],
      errors: [],
      failedAt: '',
    })
  })

  it('names a threshold in words and hides one that does nothing', () => {
    const row = readSettings({
      ...body,
      detectors: [
        {
          id: 'A',
          thresholds: [
            {
              key: 'ratio',
              label: 'Slowest against median',
              unit: 'x',
              low: 1.1,
              high: 3,
              value: 2,
              default: 2,
            },
            { key: 'min_saving_s', idle: true, value: 0, default: 0 },
          ],
        },
      ],
    })?.detectors[0]
    expect(row && shownThresholds(row).map((t) => [t.label, thresholdText(t)])).toEqual([
      ['Slowest against median', { unit: 'times', range: '1.1 to 3' }],
    ])
  })
})

describe('a threshold that is a share', () => {
  const share: Threshold = {
    key: 'share',
    label: 'Share',
    help: '',
    unit: 'share',
    low: 0.1,
    high: 0.9,
    idle: false,
    value: 0.29,
    default: 0.35,
    min: 0,
    max: 1,
    minOpen: true,
    integer: false,
    custom: true,
  }

  it('reads and is typed as a percentage, and is sent as the share it was', () => {
    expect(thresholdText(share)).toEqual({ unit: '%', range: '10 to 90' })
    expect(shownValue(share, share.value)).toBe('29')
    expect(typedValue(share, '29')).toBe(0.29)
  })

  it.each([
    ['0', 'More than 0, at most 100.'],
    ['101', 'More than 0, at most 100.'],
    ['a', 'Type a number.'],
    ['35', ''],
    ['', ''],
  ])('says what is wrong with %j before it is sent', (text, want) => {
    expect(thresholdError(share, text)).toBe(want)
  })
})

describe('fieldErrors', () => {
  it('maps field paths to the first message', () => {
    const error = {
      status: 422,
      data: {
        errors: [
          { field: 'general.polling.fast_s', message: 'too small' },
          { field: 'general.polling.fast_s', message: 'second' },
          { field: 3 },
        ],
      },
    }
    expect(fieldErrors(error)).toEqual({ 'general.polling.fast_s': 'too small' })
  })

  it('is empty for other failures', () => {
    expect(fieldErrors({ status: 'FETCH_ERROR' })).toEqual({})
    expect(fieldErrors(undefined)).toEqual({})
  })
})

describe('parseNumber', () => {
  it.each([
    ['2', 2],
    [' 0.5 ', 0.5],
    ['', null],
    ['abc', null],
    ['1e999', null],
  ])('%j gives %j', (text, want) => {
    expect(parseNumber(text)).toBe(want)
  })
})

describe('detectorPatch', () => {
  const loaded = readSettings(body)
  if (!loaded) throw new Error('fixture does not parse')
  const doc: SettingsDoc = loaded

  it('is empty when nothing differs', () => {
    expect(detectorPatch(doc, { PAR001: { enabled: true, thresholds: { ratio: '1.25' } } })).toEqual({})
  })

  it('sends only the changed switch and thresholds', () => {
    const patch = detectorPatch(doc, {
      PAR001: { enabled: false, thresholds: { ratio: '2', gap_s: '40' } },
      REG001: { enabled: false, thresholds: {} },
    })
    expect(patch).toEqual({ PAR001: { enabled: false, thresholds: { ratio: 2 } } })
  })

  it('resets a customised key with an empty box and ignores an empty default key', () => {
    const patch = detectorPatch(doc, { PAR001: { thresholds: { gap_s: '', ratio: '' } } })
    expect(patch).toEqual({ PAR001: { thresholds: { gap_s: null } } })
  })
})
