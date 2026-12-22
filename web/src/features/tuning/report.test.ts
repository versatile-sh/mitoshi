import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/tuning.json'
import {
  boxesOf,
  effectsOf,
  inScope,
  kindsOf,
  nodeOf,
  placeOf,
  readTuning,
  reasonBrief,
  reasonText,
  shareText,
  stepKinds,
  kindName,
  stillReading,
  titleOf,
  type Saving,
  type Suggestion,
} from './report'

const report = readTuning(demo)
const sum = (all: readonly number[]): number => all.reduce((a, b) => a + b, 0)

const still: Saving = {
  wallS: 0,
  runnerS: 0,
  costMicros: 0,
  monthWallS: null,
  monthRunnerS: null,
  monthCostMicros: null,
  storageBytes: 0,
  bestCase: false,
}

const suggestion = (s: Partial<Suggestion>): Suggestion => ({
  id: 'x',
  kind: 'cache',
  repo: 'o/r',
  workflow: 'ci',
  job: 'unit',
  subject: '',
  title: '',
  saving: still,
  method: '',
  confidence: 'low',
  caution: '',
  yaml: '',
  edits: [],
  ...s,
})

describe('the time map', () => {
  it('adds up: every workflow is the sum of its jobs, and every job of its steps', () => {
    expect(sum(report.map.workflows.map((w) => w.runnerS))).toBeCloseTo(report.map.runnerS, 0)
    for (const w of report.map.workflows)
      if (w.children.length > 0)
        expect(sum(w.children.map((j) => j.runnerS)) / w.runnerS, w.label).toBeCloseTo(1, 2)
  })

  it('is cut by kind of step, and into jobs once a workflow is open', () => {
    const all = boxesOf(report.map.workflows, null)
    expect(all).toHaveLength(report.map.workflows.length)
    const open = nodeOf(report.map.workflows, { repo: 'versatile-sh/web-shop', workflow: 'ci' })
    expect(open?.label).toBe('ci')
    const jobs = boxesOf(report.map.workflows, open)
    expect(jobs.map((j) => j.label)).toEqual(open?.children.map((j) => j.label))
    expect(new Set(jobs.map((j) => j.id)).size).toBe(jobs.length)
    expect(nodeOf(report.map.workflows, { repo: 'versatile-sh/web-shop' })).toBeNull()
    expect(nodeOf(report.map.workflows, { repo: 'o/none', workflow: 'ci' })).toBeNull()
  })

  it('counts what has no kind as other steps, and shares of nothing as nothing', () => {
    const leaf = { label: 'a', repo: '', kind: null, runnerS: 0, costMicros: 0, n: 1, medianS: 0, rest: true }
    expect(kindsOf({ ...leaf, children: [] })).toEqual([{ kind: 'other', runnerS: 0, pct: 0 }])
    expect(shareText(0.2)).toBe('<1%')
    expect(shareText(0)).toBe('0%')
    for (const k of stepKinds) expect(kindName[k]).not.toBe('')
  })
})

describe('a suggestion', () => {
  it('names the job it is about', () => {
    for (const s of report.suggestions) {
      expect(titleOf(s), s.kind).not.toMatch(/\bthis (job|artifact)\b/)
      expect(titleOf(s)).not.toBe('')
    }
  })
  it('puts a name in as text, whatever signs are in it', () => {
    const s = suggestion({ title: 'Give this job a cache', job: '$& $1 <b>x</b>' })
    expect(titleOf(s)).toBe('Give $& $1 <b>x</b> a cache')
    expect(placeOf(suggestion({ workflow: '' }))).toBe('o/r')
  })
  it('has a method, a change to paste or to try, and a saving that is not nothing', () => {
    for (const s of report.suggestions) {
      expect(s.method, s.id).not.toBe('')
      expect(s.yaml || s.edits.length > 0, s.id).toBeTruthy()
      expect(effectsOf(s.saving).length, s.id).toBeGreaterThan(0)
    }
  })
})

describe('effectsOf', () => {
  it('says what gets better and what gets worse, and leaves out what does not move', () => {
    const e = effectsOf({ ...still, wallS: 90, costMicros: -2_000_000, runnerS: -300 })
    expect(e.map((x) => [x.key, x.tone])).toEqual([
      ['wall', 'ok'],
      ['money', 'danger'],
    ])
    expect(e[0]?.text).toBe('1m 30s faster')
    expect(e[1]?.text).toBe('$2.00 more a run')
    expect(effectsOf(still)).toEqual([])
  })
  it('prefers the money of a month when enough days were seen', () => {
    expect(effectsOf({ ...still, costMicros: 20_000, monthCostMicros: 3_000_000 })[0]?.text).toBe(
      '$3.00 less a month',
    )
  })
})

describe('inScope', () => {
  it('keeps a row of the whole repository when one workflow is chosen', () => {
    const rows = [
      { repo: 'o/r', workflow: 'ci' },
      { repo: 'o/r', workflow: 'cd' },
      { repo: 'o/r', workflow: '' },
      { repo: 'o/x', workflow: 'ci' },
    ]
    expect(rows.filter(inScope({ repo: 'o/r', workflow: 'ci' }))).toEqual([rows[0], rows[2]])
    expect(rows.filter(inScope({}))).toHaveLength(4)
  })
})

describe('readTuning', () => {
  it('says why a workflow has no model', () => {
    for (const w of report.workflows) {
      expect(reasonText(w.reason) === '').toBe(w.reason === '')
      expect(reasonBrief(w.reason).length).toBeLessThanOrEqual(30)
    }
  })
  it('knows that an answer is not finished while GitHub is still read', () => {
    expect(stillReading(report)).toBe(0)
    const half = readTuning({ reads: { pending: 2 }, coverage: { pending: 5 } })
    expect(stillReading(half)).toBe(7)
  })
  it('drops what it does not know and never fails on a broken answer', () => {
    const r = readTuning({
      map: { workflows: [{ label: 'x', kind: 'rocket', children: 'no' }], kinds: [{ kind: 'rocket' }] },
      losses: [{ kind: 'magic' }, { kind: 'retries', examples: [null, { id: 4 }] }],
      suggestions: [{ confidence: 'certain', edits: [1, 'cache:unit'] }],
      workflows: [{ reason: 'because' }],
    })
    expect(r.map.workflows[0]).toMatchObject({ kind: null, children: [] })
    expect(r.map.kinds).toEqual([])
    expect(r.losses.map((l) => l.kind)).toEqual(['retries'])
    expect(r.suggestions[0]).toMatchObject({ confidence: 'low', edits: ['cache:unit'] })
    expect(r.workflows[0]?.reason).toBe('')
  })
})
