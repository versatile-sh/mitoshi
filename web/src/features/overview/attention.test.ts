import { describe, expect, it } from 'vite-plus/test'
import { underWorkflow } from '../../lib/workflow'
import type { Conclusion, RunSummary } from '../../model/types'
import { runOf } from '../shares/fixture'
import { needsAttention } from './attention'

const HOUR = 3_600_000

let id = 0

const run = (hour: number, conclusion: Conclusion, over: Partial<RunSummary> = {}): RunSummary =>
  runOf({
    id: ++id,
    branch: 'feat/a',
    event: 'push',
    conclusion,
    created_at: new Date(hour * HOUR).toISOString(),
    ...over,
  })

const lane = (hour: number, repo: string, over: Partial<RunSummary> = {}): RunSummary =>
  run(hour, 'failure', { repo, ...over })

const order = (runs: RunSummary[]): string[] => needsAttention(runs).map((t) => t.run.repo)

const at = (hour: number): string => new Date(hour * HOUR).toISOString()

const update = (hour: number, conclusion: Conclusion, name: string): RunSummary => {
  const title = `${name} - Update #${hour}`
  return underWorkflow(run(hour, conclusion, { workflow: title, title, branch: 'main' }))
}

describe('needsAttention', () => {
  describe('when the last runs of a branch failed', () => {
    it('is one row with the newest failure, how many failed in a row and since when', () => {
      const runs = [run(9, 'timed_out'), run(7, 'failure'), run(5, 'success'), run(3, 'failure')]
      expect(needsAttention(runs)).toMatchObject([
        { open: true, streak: 2, since: at(7), run: { created_at: at(9) } },
      ])
    })

    it('looks through runs that were cancelled, were skipped or are still going', () => {
      const runs = [
        run(9, 'success', { status: 'in_progress' }),
        run(8, 'cancelled'),
        run(7, 'failure'),
        run(6, 'skipped'),
        run(5, 'failure'),
      ]
      expect(needsAttention(runs)).toMatchObject([{ open: true, streak: 2, since: at(5) }])
    })

    it('counts failures from before the range', () => {
      const inRange = [run(9, 'failure')]
      const before = [run(3, 'failure'), run(1, 'failure')]
      expect(needsAttention(inRange, [...inRange, ...before])).toMatchObject([{ streak: 3, since: at(1) }])
    })
  })

  describe('when a run passed after the failure', () => {
    it('is no longer open', () => {
      const runs = [run(9, 'success'), run(7, 'failure'), run(6, 'failure')]
      expect(needsAttention(runs)).toMatchObject([{ open: false, streak: 2, run: { created_at: at(7) } }])
    })
  })

  describe('when several branches failed', () => {
    it('puts what still fails first, the default branch before the others, then the newest', () => {
      const runs = [
        run(20, 'success', { repo: 'o/healed' }),
        lane(19, 'o/healed'),
        lane(18, 'o/new'),
        lane(10, 'o/old'),
        lane(4, 'o/main', { branch: 'main' }),
      ]
      expect(order(runs)).toEqual(['o/main', 'o/new', 'o/old', 'o/healed'])
    })

    it('tells workflows and branches of one repository apart', () => {
      const runs = [
        lane(9, 'o/a'),
        lane(8, 'o/a', { workflow: 'release' }),
        lane(7, 'o/a', { branch: 'feat/b' }),
        lane(6, 'o/a'),
      ]
      expect(needsAttention(runs).map((t) => t.streak)).toEqual([2, 1, 1])
    })
  })

  describe('with updates of Dependabot', () => {
    it('does not take one update for repaired because another one passed', () => {
      const runs = [update(9, 'success', 'pip in /.'), update(8, 'failure', 'npm_and_yarn in /web')]
      expect(needsAttention(runs)).toMatchObject([{ open: true, run: { created_at: at(8) } }])
    })

    it('takes it for repaired once the same update passed', () => {
      const runs = [update(9, 'success', 'pip in /.'), update(8, 'failure', 'pip in /.')]
      expect(needsAttention(runs)).toMatchObject([{ open: false }])
    })

    it('puts all that fail in one repository in one row and counts them', () => {
      const runs = ['pip in /.', 'npm_and_yarn in /web', 'docker in /.'].map((name, i) =>
        update(9 - i, 'failure', name),
      )
      expect(needsAttention(runs)).toMatchObject([{ updates: 3, run: { created_at: at(9) } }])
    })
  })

  it('is empty when nothing failed', () => {
    expect(needsAttention([run(2, 'success'), run(1, 'cancelled')])).toEqual([])
  })
})
