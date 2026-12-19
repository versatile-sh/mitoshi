import { describe, expect, it } from 'vite-plus/test'
import {
  isAnalysisResult,
  isCompareResult,
  isDiagnosisResult,
  isFindingResult,
  isFixPromptResult,
  isInsightResult,
  isLogHitsResult,
  isPrChecksResult,
  isRunSummaryResult,
  isTrendSeriesResult,
} from './guards'
import { isResultKind, kindOfTool, registry, resolveResult, toolKinds } from './registry'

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
    it('refuses savings whose numbers are missing', () => {
      expect(isFindingResult({ findings: [{ ...finding, savings: {} }] })).toBe(false)
      expect(isFindingResult({ findings: [{ ...finding, savings: { seconds: 'x', usd: null } }] })).toBe(
        false,
      )
    })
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

const runRef = { repo: 'o/r', id: 7, attempt: 1 }

const analysis = {
  totals: { wall_s: 120, runner_s: 300, queue_s: 4, saved_s: 12, cost_usd: null },
  coverage: { sources: [], skipped: [{ id: 'RES002', reason: 'no samples' }] },
  findings: [finding],
}

const compare = {
  a: { run: runRef, wall_s: 100 },
  b: { run: { ...runRef, id: 8 }, wall_s: 130 },
  jobs: [{ job: 'build', a_s: 60, b_s: 90, delta_s: 30, delta_pct: 50 }],
  steps: [{ job: 'build', step: 'Run tests', a_s: 40, b_s: null, delta_s: null, delta_pct: null }],
}

const hit = {
  t: '2026-12-18T10:00:00Z',
  repo: 'o/r',
  run_id: 7,
  attempt: 1,
  job_id: 9,
  level: 'error',
  workflow: 'ci.yml',
  job: 'build',
  step: 'Run tests',
  text: 'FAIL TestLogin',
}

const prChecks = {
  pr: { repo: 'o/r', number: 12, state: 'open', draft: false },
  checks: [
    {
      id: 1,
      name: 'build',
      status: 'completed',
      conclusion: 'success',
      duration_s: 61,
      run_id: 7,
      required: true,
    },
  ],
  checks_total: 1,
  truncated: false,
  title: 'Speed up the cache',
}

describe('new result guards', () => {
  describe('analysis', () => {
    it('accepts totals with a findings list', () => {
      expect(isAnalysisResult(analysis)).toBe(true)
    })
    it('rejects a payload without totals or with a bad finding', () => {
      expect(isAnalysisResult({ findings: [] })).toBe(false)
      expect(isAnalysisResult({ ...analysis, findings: [{ nope: true }] })).toBe(false)
    })
  })

  describe('compare', () => {
    it('accepts two runs and rows with missing sides', () => {
      expect(isCompareResult(compare)).toBe(true)
    })
    it('rejects a row whose delta is text', () => {
      expect(isCompareResult({ ...compare, jobs: [{ ...compare.jobs[0], delta_s: 'big' }] })).toBe(false)
    })
  })

  describe('fix prompt', () => {
    it('accepts a run and a prompt', () => {
      expect(isFixPromptResult({ run: runRef, prompt: '# Fix it' })).toBe(true)
    })
    it('rejects a prompt that is not text', () => {
      expect(isFixPromptResult({ run: runRef, prompt: 3 })).toBe(false)
    })
  })

  describe('log hits', () => {
    it('accepts lines with a total, with or without a job id', () => {
      const { job_id: _job, ...bare } = hit
      expect(isLogHitsResult({ lines: [hit, bare], total: 2 })).toBe(true)
    })
    it('rejects a line without text', () => {
      expect(isLogHitsResult({ lines: [{ ...hit, text: undefined }], total: 1 })).toBe(false)
    })
  })

  describe('pr checks', () => {
    it('accepts a pull request with its checks', () => {
      expect(isPrChecksResult(prChecks)).toBe(true)
    })
    it('rejects an unknown check status', () => {
      expect(isPrChecksResult({ ...prChecks, checks: [{ ...prChecks.checks[0], status: 'exploded' }] })).toBe(
        false,
      )
    })
  })
})

describe('registry', () => {
  it('maps the tools of the new kinds', () => {
    expect(kindOfTool('analyze_run')).toBe('analysis')
    expect(kindOfTool('compare_runs')).toBe('compare')
    expect(kindOfTool('get_fix_prompt')).toBe('fix_prompt')
    expect(kindOfTool('search_logs')).toBe('log_hits')
    expect(kindOfTool('get_pr')).toBe('pr_checks')
  })

  it('resolves a valid payload of each new kind and falls back on an invalid one', () => {
    const valid: Record<string, unknown> = {
      analysis,
      compare,
      fix_prompt: { run: runRef, prompt: 'x' },
      log_hits: { lines: [hit], total: 1 },
      pr_checks: prChecks,
    }
    for (const [name, data] of Object.entries(valid)) {
      expect(resolveResult(name, data).status).toBe('ok')
      expect(resolveResult(name, { wrong: true }).status).toBe('invalid')
    }
  })
})

describe('registry kinds', () => {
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

describe('tool registry coverage', () => {
  it('maps every tool to a registered kind', () => {
    for (const kind of Object.values(toolKinds)) expect(isResultKind(kind)).toBe(true)
  })

  it('rejects an empty payload for every tool kind', () => {
    for (const [tool, kind] of Object.entries(toolKinds)) {
      expect(kindOfTool(tool)).toBe(kind)
      expect(resolveResult(kind, {}).status).toBe('invalid')
      expect(resolveResult(kind, null).status).toBe('invalid')
    }
  })

  it('treats an unmapped tool as no kind so the raw fallback renders', () => {
    expect(kindOfTool('unlisted_tool')).toBeNull()
    expect(resolveResult('unlisted_tool', {}).status).toBe('unknown-kind')
  })
})
