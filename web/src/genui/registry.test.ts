import { describe, expect, it } from 'vite-plus/test'
import {
  isDiagnosisResult,
  isFindingResult,
  isInsightResult,
  isRunSummaryResult,
  isTrendSeriesResult,
} from './guards'
import { isResultKind, kindOfTool, registry, resolveResult } from './registry'

const finding = {
  id: 'f1',
  detector: 'cache-miss',
  target: 'job',
  title: 'Cache never restored',
  severity: 'high',
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: {},
  savings: { seconds: 40, usd: null },
  action: { kind: 'config', text: 'Key the cache on the lockfile' },
}

const failure = {
  id: 'x1',
  job_id: 7,
  kind: 'test',
  title: 'TestLogin failed',
  message: 'boom',
  excerpt: null,
  hint: 'Run it locally',
}

const summary = {
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci.yml',
  status: 'completed',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 90,
  jobs_done: 2,
  jobs_total: 2,
  findings: 0,
}

describe('result guards', () => {
  describe('finding', () => {
    it('accepts findings with a savings object and an action text', () => {
      expect(isFindingResult({ findings: [finding] })).toBe(true)
    })
    it('rejects an unknown severity', () => {
      expect(isFindingResult({ findings: [{ ...finding, severity: 'urgent' }] })).toBe(false)
    })
    it('rejects a payload without the findings list', () => {
      expect(isFindingResult({ rows: [] })).toBe(false)
    })
  })

  describe('diagnosis', () => {
    it('accepts a run ref with failures', () => {
      expect(isDiagnosisResult({ run: { repo: 'o/r', id: 1, attempt: 1 }, failures: [failure] })).toBe(true)
    })
    it('rejects an unknown failure kind', () => {
      expect(
        isDiagnosisResult({
          run: { repo: 'o/r', id: 1, attempt: 1 },
          failures: [{ ...failure, kind: 'nope' }],
        }),
      ).toBe(false)
    })
    it('rejects a run ref with a text id', () => {
      expect(isDiagnosisResult({ run: { repo: 'o/r', id: '1', attempt: 1 }, failures: [] })).toBe(false)
    })
  })

  describe('run summary', () => {
    it('accepts a list of run summaries', () => {
      expect(isRunSummaryResult({ runs: [summary] })).toBe(true)
    })
    it('rejects runs that are not an array', () => {
      expect(isRunSummaryResult({ runs: 'none' })).toBe(false)
    })
  })

  describe('trend series', () => {
    it('accepts finite values and a known tone', () => {
      expect(isTrendSeriesResult({ label: 'p50', values: [1, 2, 3], tone: 'ok' })).toBe(true)
    })
    it('rejects a non-finite value', () => {
      expect(isTrendSeriesResult({ label: 'p50', values: [1, Number.NaN] })).toBe(false)
    })
    it('rejects an unknown tone', () => {
      expect(isTrendSeriesResult({ label: 'p50', values: [1, 2], tone: 'loud' })).toBe(false)
    })
  })

  describe('insight', () => {
    it('accepts an empty group list', () => {
      expect(isInsightResult({ groups: [] })).toBe(true)
    })
    it('rejects a non-numeric analysed count', () => {
      expect(isInsightResult({ groups: [], analysed: 'many' })).toBe(false)
    })
  })
})

describe('registry', () => {
  it('knows every registered kind and nothing inherited', () => {
    expect(Object.keys(registry).every(isResultKind)).toBe(true)
    expect(isResultKind('toString')).toBe(false)
    expect(isResultKind('constructor')).toBe(false)
  })

  it('maps MCP tools to result kinds', () => {
    expect(kindOfTool('get_findings')).toBe('finding')
    expect(kindOfTool('list_runs')).toBe('run_summary')
    expect(kindOfTool('get_diagnosis')).toBe('diagnosis')
    expect(kindOfTool('run_diagnosis')).toBeNull()
    expect(kindOfTool('delete_everything')).toBeNull()
    expect(kindOfTool('__proto__')).toBeNull()
  })

  it('resolves a valid payload to an element', () => {
    expect(resolveResult('finding', { findings: [finding] }).status).toBe('ok')
  })

  it('flags a payload that does not match its kind', () => {
    expect(resolveResult('finding', { findings: [{ nope: true }] }).status).toBe('invalid')
  })

  it('flags an unknown kind instead of rendering it', () => {
    expect(resolveResult('script', { html: '<img onerror=x>' }).status).toBe('unknown-kind')
  })
})
