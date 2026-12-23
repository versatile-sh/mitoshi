import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/tuning.json'
import {
  boxesOf,
  byWaiting,
  effectsOf,
  figuresOf,
  inScope,
  kindName,
  kindsOf,
  nodeOf,
  nodesIn,
  placeOf,
  readTuning,
  reasonBrief,
  reasonText,
  shareText,
  stepKinds,
  stepName,
  stillReading,
  titleOf,
  type Saving,
  type Suggestion,
  type TimeNode,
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

const part = (n: Partial<TimeNode>): TimeNode => ({
  label: 'a',
  repo: '',
  kind: null,
  runnerS: 1,
  costMicros: 0,
  n: 1,
  medianS: 0,
  rest: false,
  kinds: [],
  children: [],
  ...n,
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

  it('is narrowed to one repository, to one workflow of every repository, or to both', () => {
    const rest = part({ label: 'Everything else', rest: true })
    const all = [
      part({ repo: 'o/r', label: 'ci' }),
      part({ repo: 'o/r', label: 'cd' }),
      part({ repo: 'o/x', label: 'ci' }),
      rest,
    ]
    expect(nodesIn(all, {})).toEqual(all)
    expect(nodesIn(all, { repo: 'o/r' })).toEqual([all[0], all[1]])
    expect(nodesIn(all, { workflow: 'ci' })).toEqual([all[0], all[2]])
    expect(nodesIn(all, { repo: 'o/x', workflow: 'cd' })).toEqual([])
  })

  it('keeps what adds up the small ones when the server narrowed it already', () => {
    const own = [part({ repo: 'o/r', label: 'ci' }), part({ label: 'Everything else', rest: true })]
    expect(nodesIn(own, { repo: 'o/r' })).toEqual(own)
  })

  it('counts what has no kind as other steps, and shares of nothing as nothing', () => {
    expect(kindsOf([part({ runnerS: 0 })])).toEqual([{ kind: 'other', runnerS: 0, pct: 0 }])
    expect(shareText(0.2)).toBe('<1%')
    expect(shareText(0)).toBe('0%')
    for (const k of stepKinds) expect(kindName[k]).not.toBe('')
  })

  it('takes the time by kind from the server, which knows the kind of the steps that are too small to show', () => {
    const flow = part({
      runnerS: 100,
      kinds: [
        { kind: 'test', runnerS: 70, pct: 70 },
        { kind: 'other', runnerS: 30, pct: 30 },
      ],
      children: [part({ runnerS: 100, rest: true })],
    })
    expect(kindsOf([flow, part({ runnerS: 100, kind: 'test' })])).toEqual([
      { kind: 'test', runnerS: 170, pct: 85 },
      { kind: 'other', runnerS: 30, pct: 15 },
    ])
  })

  it('names the large steps of no known kind, those of many jobs together, and keeps the rest as one box', () => {
    const step = (label: string, runnerS: number): TimeNode => part({ label, runnerS, kind: 'other' })
    const flow = part({
      label: 'ci',
      repo: 'o/r',
      runnerS: 1000,
      children: [
        part({
          runnerS: 700,
          children: [
            part({ label: 'Run go test', kind: 'test', runnerS: 300 }),
            step('Layout integrity', 390),
            step('Choose what runs', 10),
          ],
        }),
        part({
          runnerS: 300,
          children: [
            step('Layout integrity', 210),
            step('Run ./.github/actions/shinsoku', 80),
            part({ rest: true, runnerS: 10 }),
          ],
        }),
      ],
    })
    const [box] = boxesOf([flow], null)
    expect(box?.children?.map((b) => [b.label, b.value])).toEqual([
      ['Layout integrity', 600],
      ['shinsoku', 80],
      ['Other steps', 20],
      ['Tests', 300],
    ])
    expect(new Set(box?.children?.map((b) => b.id)).size).toBe(4)
  })

  it('says in a small box what tells a workflow apart: its own name, or the repository when many have that name', () => {
    const flows = [
      part({ repo: 'o/shop', label: 'ci' }),
      part({ repo: 'o/api', label: 'ci' }),
      part({ repo: 'o/api', label: 'nightly' }),
      part({ label: 'Everything else', rest: true }),
    ]
    expect(boxesOf(flows, null).map((b) => b.short ?? b.label)).toEqual([
      'shop',
      'api',
      'nightly',
      'Everything else',
    ])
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
    expect(e.map((x) => [x.key, x.worse])).toEqual([
      ['wall', false],
      ['money', true],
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

describe('figuresOf', () => {
  it('writes what a change moves with a sign, less being the saving', () => {
    const f = figuresOf({ ...still, wallS: 90, monthWallS: 7200, monthCostMicros: -3_000_000 })
    expect(f.run).toEqual({ text: '−1m 30s', worse: false })
    expect(f.month).toEqual({ text: '−2h 00m', worse: false })
    expect(f.runners).toEqual({ text: '+$3.00', worse: true })
  })

  it('counts the time of the runners where they have no price', () => {
    expect(figuresOf({ ...still, monthCostMicros: 0, monthRunnerS: 600 }).runners?.text).toBe('−10m 00s')
  })

  it('counts the runners of one run where too few days were seen for a month', () => {
    const { month, runners } = figuresOf({ ...still, runnerS: 74, costMicros: 33_745 })
    expect(month).toBeNull()
    expect(runners).toEqual({ text: '−$0.03/run', worse: false })
    expect(figuresOf({ ...still, runnerS: 74 }).runners?.text).toBe('−1m 14s/run')
  })

  it('has no figure for what does not move', () => {
    expect(figuresOf(still)).toEqual({ run: null, month: null, runners: null })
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
  it('puts the workflow people wait for most first, and those without a model last', () => {
    const rows = byWaiting(report.workflows)
    const tried = rows.filter((w) => w.reason === '')
    expect(rows.slice(0, tried.length)).toEqual(tried)
    const waits = tried.map((w) => w.rate.perMonth * w.check.wallS)
    expect(waits).toEqual(waits.toSorted((a, b) => b - a))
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

describe('titleOf', () => {
  it('sets the names of the repository apart and never shows the commit of a pinned action', () => {
    const [first] = report.suggestions
    const share = { ...first!, kind: 'share', subject: `Run actions/setup-go@${'d8cbb8045d'.repeat(4)}` }
    expect(titleOf(share, (name) => `<${name}>`)).toBe('Do <actions/setup-go> once and share what it makes')
    expect(titleOf(suggestion({ kind: 'undep', job: 'e2e', subject: 'Run unit' }))).toBe(
      'Start e2e without waiting for Run unit',
    )
  })
})

describe('stepName', () => {
  it('is the name everywhere else, and the folder alone for an action of the repository', () => {
    expect(stepName(`Run actions/setup-go@${'d8cbb8045d'.repeat(4)}`)).toBe('actions/setup-go')
    expect(stepName('Run npm ci')).toBe('npm ci')
    expect(stepName('Run ./.github/actions/shinsoku')).toBe('shinsoku')
    expect(stepName('Post Run ./.github/actions/browser')).toBe('Post browser')
    expect(stepName('Run ./gradlew assembleRelease')).toBe('./gradlew assembleRelease')
    expect(stepName('Run ./scripts/build.sh')).toBe('./scripts/build.sh')
  })
})
