import { describe, expect, it } from 'vite-plus/test'
import type { CacheUse, JobCaches, RunCaches } from '../../performance/cacheUses'
import type { JobView, StepView } from '../../../model/types'
import { job } from '../testViews'
import { faceOf, type Face } from './fold'
import { NO_GRAPH } from './graph'
import {
  columnWidth,
  FOOT,
  hasNotes,
  isExplained,
  keepsNotes,
  legNameWidth,
  nodePieces,
  notesOf,
  paceOf,
  sizeOf,
  speaker,
  splitName,
  stateOf,
  timeOfNode,
} from './node'
import { planOf, type Box } from './plan'

const step = (number: number, over: Partial<StepView> = {}): StepView => ({
  number,
  name: `step ${number}`,
  status: 'completed',
  conclusion: 'success',
  duration_s: 10,
  pct_of_job: 0,
  kind: 'test',
  ...over,
})

const use = (at: number, result: CacheUse['result']): CacheUse => ({
  step: at,
  name: 'go',
  action: 'actions/cache',
  result,
  key: 'k',
  sizeBytes: null,
  ms: null,
})

const read = (jobId: number, uses: CacheUse[], state: JobCaches['state'] = 'read'): JobCaches => ({
  jobId,
  name: '',
  state,
  uses,
})

const facts = (...jobs: JobCaches[]): RunCaches => ({ jobs, pending: 0, reason: '' })

const box = (...jobs: Partial<JobView>[]): Face =>
  faceOf(
    {
      id: 'race',
      name: 'race',
      legs: jobs.map((j, i) => ({ job: job({ id: i + 1, ...j }), name: String(i) })),
    },
    false,
  )

const many = (...first: Partial<JobView>[]): Face => box(...first, ...Array.from({ length: 40 }, () => ({})))

const fails = (duration_s: number): Partial<JobView> => ({
  conclusion: 'failure',
  started_at: '2026-12-18T00:00:00Z',
  duration_s: 100,
  step_views: [
    step(1, { duration_s: 100 - duration_s }),
    step(2, { name: 'Run the browser tests', duration_s, conclusion: 'failure' }),
  ],
})

const grows = (b: Face): number => sizeOf(b, true).height - sizeOf(b, false).height

describe('the notes of a node', () => {
  it('of a matrix add up its restores and take its longest wait', () => {
    const matrix = box({ queue_s: 70 }, { queue_s: 200 }, { queue_s: 3 })
    const caches = facts(read(1, [use(1, 'exact')]), read(2, [use(4, 'missed')]))
    expect(notesOf(matrix, caches, 0)).toEqual({
      hit: 1,
      miss: 1,
      why: '',
      broken: null,
      failed: 0,
      wait: { seconds: 200, cause: 'for a runner' },
      first: { job: 2, step: 4 },
      firstHit: { job: 1, step: 1 },
    })
  })

  it('say how many jobs of a folded matrix failed, which has no row for all of them', () => {
    const failure = { conclusion: 'failure' } as const
    expect(notesOf(many(failure, {}, failure), undefined, 0).failed).toBe(2)
    expect(notesOf(box(failure, failure), undefined, 0).failed).toBe(0)
    expect(keepsNotes(many(failure), undefined)).toBe(true)
  })

  it('leave the hits out where a failure, a miss and a wait take the room', () => {
    const caches = facts(read(1, [use(1, 'exact')]), read(2, [use(4, 'missed')]))
    const failure = { conclusion: 'failure' } as const
    expect(notesOf(many(failure, { queue_s: 200 }), caches, 0)).toMatchObject({ failed: 1, miss: 1, hit: 0 })
    expect(notesOf(many(failure), caches, 0)).toMatchObject({ failed: 1, miss: 1, hit: 1 })
  })

  it('leave a short wait out', () => {
    expect(hasNotes(notesOf(box({ queue_s: 29 }), undefined, 0))).toBe(false)
    expect(hasNotes(notesOf(box({ queue_s: 30 }), undefined, 0))).toBe(true)
  })

  describe('of a job that failed', () => {
    const why = 'after Build failed'

    it('name the step that broke it where the strip has no room for that', () => {
      expect(notesOf(box(fails(5)), undefined, 0).broken).toEqual({
        job: 1,
        step: 2,
        name: 'Run the browser tests',
      })
      expect(notesOf(box(fails(80)), undefined, 0).broken).toBeNull()
    })

    it('name it in a matrix also when it took long, since no row has the room', () => {
      expect(notesOf(box({}, fails(80)), undefined, 0).broken?.job).toBe(2)
    })

    it('say why instead where another job failed first', () => {
      expect(notesOf({ ...box(fails(5)), why }, undefined, 0)).toMatchObject({ broken: null, why })
    })

    it('leave the reason to the place of the strip where the job never ran', () => {
      const never = { ...box({ conclusion: 'skipped' }), why }
      expect(isExplained(never)).toBe(true)
      expect(hasNotes(notesOf(never, undefined, 0))).toBe(false)
      expect(isExplained({ ...box(fails(5)), why })).toBe(false)
    })
  })
})

describe('the line for the notes', () => {
  const cached = { step_views: [step(1, { kind: 'cache' })] }

  it('is kept while a job can still tell something, so that nothing moves when it does', () => {
    expect(keepsNotes(box({ status: 'in_progress' }), undefined)).toBe(true)
    expect(keepsNotes(box(cached), undefined)).toBe(true)
    expect(keepsNotes(box(cached), facts(read(1, [], 'pending')))).toBe(true)
  })

  it('is gone when everything was read and there is nothing to say', () => {
    expect(keepsNotes(box({}), undefined)).toBe(false)
    expect(keepsNotes(box(cached), facts(read(1, [use(1, 'saved')])))).toBe(false)
  })

  it('is as high under a matrix as the foot that is drawn there', () => {
    expect(grows(box({}, {}))).toBe(FOOT)
  })
})

describe('the size of a folded matrix', () => {
  const failure = { conclusion: 'failure' } as const

  it('has the height of a single job with notes while nothing failed, and more room for its head', () => {
    const alone = sizeOf(box({}), true)
    expect(sizeOf(many(), false).height).toBe(alone.height)
    expect(sizeOf(many(), false).width).toBeGreaterThan(alone.width)
  })

  it('grows by the jobs that failed', () => {
    expect(sizeOf(many(failure, failure), true).height).toBe(sizeOf(box({}, {}), true).height)
    expect(sizeOf(many(failure, failure), true).width).toBe(sizeOf(many(), true).width)
  })
})

const opened = (name: string): Face =>
  faceOf(
    {
      id: 'test',
      name: 'test',
      legs: Array.from({ length: 100 }, (_, i) => ({ job: job({ id: i + 1 }), name: `${name} ${i}` })),
    },
    true,
  )

describe('the columns of a large open matrix', () => {
  it('are wider when the names of its jobs are long, so that they can be told apart', () => {
    expect(columnWidth(opened('freebsd go 1.26'))).toBeGreaterThan(columnWidth(opened('linux')))
    expect(legNameWidth(opened('freebsd go 1.26'))).toBeGreaterThan(legNameWidth(opened('linux')))
  })

  it('are as many as fill the node', () => {
    const { width } = sizeOf(opened('linux'), false)
    expect(width / columnWidth(opened('linux'))).toBe(4)
    expect(sizeOf(opened('linux'), false, 'narrow').width).toBeLessThan(width)
  })
})

describe('the name of a job in its matrix', () => {
  it('keeps its last word whole and lets the others go first', () => {
    expect(splitName('freebsd go 1.26 shard 17')).toEqual(['freebsd go 1.26 shard', '17'])
    expect(splitName('darwin')).toEqual(['', 'darwin'])
  })
})

describe('the pieces of a node', () => {
  it('show a miss of no time at all in the strip of a matrix', () => {
    const matrix = box(
      { duration_s: 900, step_views: [step(1, { duration_s: 0 }), step(2, { duration_s: 900 })] },
      { duration_s: 1800 },
    )
    const [first] = matrix.legs
    const drawn = first ? nodePieces(matrix, first.job, facts(read(1, [use(1, 'missed')])), 0) : []
    expect(drawn.map((p) => p.tone)).toEqual(['miss', 'work'])
  })
})

describe('speaker', () => {
  it('is the job that failed, else one that runs, else the longest', () => {
    const jobs = [{ duration_s: 5 }, { duration_s: 50 }, { duration_s: 9 }]
    expect(speaker(box(...jobs))?.id).toBe(2)
    expect(speaker(box(...jobs, { status: 'in_progress' }))?.id).toBe(4)
    expect(
      speaker(box({ status: 'in_progress', duration_s: 9 }, { status: 'in_progress', duration_s: 90 }))?.id,
    ).toBe(2)
    expect(speaker(box(...jobs, { status: 'in_progress' }, { conclusion: 'failure' }))?.id).toBe(5)
  })
})

describe('how often the strips of a node move', () => {
  it('is once for about a pixel, whatever the length of the job', () => {
    expect(paceOf(box({ duration_s: 40 }))).toBe(1)
    expect(paceOf(box({ duration_s: 400 }))).toBe(2)
    expect(paceOf(box({ duration_s: 1200 }))).toBe(5)
    expect(paceOf(box({ duration_s: 40_000 }))).toBe(30)
  })

  it('is slower in a matrix, whose strips are shorter', () => {
    expect(paceOf(box({ duration_s: 400 }, { duration_s: 40 }))).toBe(5)
  })
})

const boxWith = (...jobs: JobView[]): Box => {
  const [first] = planOf(jobs, NO_GRAPH).boxes
  if (!first) throw new Error('no box')
  return first
}

describe('a node of jobs that were not run again', () => {
  const old = job({
    id: 1,
    name: 'race (1)',
    group: 'race',
    conclusion: 'success',
    kept: true,
    duration_s: 0,
  })
  const ran = job({ id: 2, name: 'race (2)', group: 'race', conclusion: 'success', duration_s: 40 })

  it('says that they are from earlier, and is as quiet as one that was skipped', () => {
    const one = boxWith(old)
    expect([timeOfNode(one, 0), stateOf(one)]).toEqual(['earlier', 'skipped'])
  })

  it('has the time of the ones that ran as soon as one did', () => {
    const both = boxWith(old, ran)
    expect([timeOfNode(both, 0), stateOf(both)]).toEqual(['40s', 'done'])
  })

  it('stays red when one failed: the run is still red because of it', () => {
    expect(stateOf(boxWith({ ...old, conclusion: 'failure' }))).toBe('failed')
  })
})
