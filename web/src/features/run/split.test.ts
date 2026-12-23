import { describe, expect, it } from 'vite-plus/test'
import { duration } from '../../lib/format'
import type { JobView, RunView, ShardSet } from '../../model/types'
import { splitsOf, splitWords } from './split'
import { job, view } from './testViews'

const part = (group: string, index: number, over: Partial<JobView>): JobView =>
  job({
    id: group.length * 100 + index,
    name: `${group} (${index})`,
    group,
    index,
    started_at: '2026-12-18T00:00:00Z',
    conclusion: 'success',
    ...over,
  })

const partsOf = (group: string, seconds: readonly number[]): JobView[] =>
  seconds.map((duration_s, i) => part(group, i, { duration_s }))

const setOf = (like: ShardSet, group: string, balanced: boolean): ShardSet => ({ ...like, group, balanced })

const runOf = (jobs: JobView[], balanced: Readonly<Record<string, boolean>>): RunView => {
  const run = view(jobs)
  const [set] = run.shards ?? []
  return {
    ...run,
    shards: set ? Object.entries(balanced).map(([group, b]) => setOf(set, group, b)) : [],
  }
}

const firstOf = (jobs: JobView[], balanced: boolean) => splitsOf(runOf(jobs, { e2e: balanced }), 0)[0]

const slow = (balanced: boolean) => firstOf(partsOf('e2e', [100, 90, 10]), balanced)?.parts.map((p) => p.slow)

const judged = (jobs: JobView[], balanced: boolean) => firstOf(jobs, balanced)?.verdict

const running = (index: number, duration_s: number): JobView =>
  part('e2e', index, { status: 'in_progress', conclusion: '', duration_s })

const waiting = (index: number): JobView =>
  part('e2e', index, { status: 'queued', conclusion: '', duration_s: 0, started_at: null })

const saidOf = (jobs: JobView[], balanced: boolean, first = false): string => {
  const split = firstOf(jobs, balanced)
  return split ? splitWords(split, first) : ''
}

const stopped = (conclusion: 'cancelled' | 'timed_out'): string =>
  saidOf([part('e2e', 0, { duration_s: 1829, conclusion }), part('e2e', 1, { duration_s: 217 })], false)

describe('splitsOf', () => {
  it('puts the job that an even split would help most first, and the even ones last', () => {
    const run = runOf(
      [...partsOf('even', [900, 100]), ...partsOf('some', [100, 40]), ...partsOf('much', [600, 60])],
      { even: true, some: false, much: false },
    )
    expect(splitsOf(run, 0).map((s) => s.name)).toEqual(['much', 'some', 'even'])
  })

  it('counts the parts from 1, whatever the workflow counts from', () => {
    const split = firstOf(partsOf('e2e', [30, 10]), false)
    expect(split?.parts.map((p) => p.name)).toEqual(['part 1', 'part 2'])
  })

  it('marks the parts that hold the job up, and none of an even split', () => {
    expect(slow(false)).toEqual([true, true, false])
    expect(slow(true)).toEqual([false, false, false])
  })

  it('leaves out a part that was skipped, and keeps the number of the others', () => {
    const jobs = [
      part('e2e', 0, { duration_s: 30 }),
      part('e2e', 1, { conclusion: 'skipped' }),
      part('e2e', 2, { duration_s: 20 }),
    ]
    const split = firstOf(jobs, true)
    expect(split?.parts.map((p) => p.name)).toEqual(['part 1', 'part 3'])
    expect(split?.average).toBe(25)
  })

  it('judges a split when all of its parts have ended, an uneven one at once', () => {
    const under = [part('e2e', 0, { duration_s: 300 }), running(1, 300)]
    expect(judged(partsOf('e2e', [300, 300]), true)).toBe('even')
    expect(judged(under, true)).toBeNull()
    expect(judged(under, false)).toBe('uneven')
  })

  it('calls no split even whose parts differ, also when they are too short to matter', () => {
    expect(judged(partsOf('e2e', [29, 17, 18]), true)).toBe('small')
  })
})

describe('splitWords', () => {
  it('says what a split is once, for the first job, with the word of the specialist in brackets', () => {
    expect(saidOf(partsOf('e2e', [60, 60]), true, true)).toBe(
      'Split into 2 parts, each on a machine of its own (shards); the slowest one decides when the job ends. They ran equally long.',
    )
    expect(saidOf(partsOf('e2e', [60, 60]), true)).toBe('Split into 2 parts. They ran equally long.')
  })

  it('says which part held the job up, against the others, and what an even split would save', () => {
    expect(saidOf(partsOf('e2e', [822, 125, 147, 125]), false)).toBe(
      `Split into 4 parts. Part 1 ran ${duration(822)}, the others ran ${duration(397 / 3)} on average. Evenly split, the job would end about 9 min sooner.`,
    )
  })

  it('names the other one of two parts', () => {
    expect(saidOf(partsOf('e2e', [60, 300]), false)).toBe(
      `Split into 2 parts. Part 2 ran ${duration(300)}, part 1 ran ${duration(60)}. Evenly split, the job would end about 2 min sooner.`,
    )
  })

  it('says how a part ended that was stopped', () => {
    expect(stopped('cancelled')).toContain(`Part 1 was cancelled after ${duration(1829)}, part 2 ran`)
    expect(stopped('timed_out')).toContain(`Part 1 timed out after ${duration(1829)}, part 2 ran`)
  })

  it('says what little an even split would still save', () => {
    expect(saidOf(partsOf('e2e', [280, 300, 260]), true)).toBe(
      `Split into 3 parts. They ran about equally long: an even split would save ${duration(20)} at most.`,
    )
  })

  it('does not say equally long of parts that differ and are too short to matter', () => {
    expect(saidOf(partsOf('e2e', [29, 17, 18]), true)).toBe(
      `Split into 3 parts. They did not run equally long, but an even split would save only ${duration(29 - 64 / 3)}.`,
    )
  })

  describe('while parts still run or wait', () => {
    it('counts them and gives no verdict on an even split', () => {
      expect(saidOf([running(0, 60), running(1, 60), waiting(2)], true)).toBe(
        'Split into 3 parts. 2 still run and 1 waits for a machine.',
      )
    })

    it('promises nothing as long as the others can still take longer', () => {
      expect(saidOf([running(0, 900), running(1, 60), waiting(2)], false)).toBe(
        `Split into 3 parts. 2 still run and 1 waits for a machine. Part 1 has run for ${duration(900)} so far, part 2 has run for ${duration(60)} so far.`,
      )
    })

    it('says what was lost already when only the slowest part is left', () => {
      const ended = part('e2e', 1, { duration_s: 300 })
      expect(saidOf([running(0, 900), ended], false)).toBe(
        `Split into 2 parts. Part 1 has run for ${duration(900)} so far, part 2 ran ${duration(300)}. Evenly split, the job would end at least 5 min sooner.`,
      )
    })
  })
})
