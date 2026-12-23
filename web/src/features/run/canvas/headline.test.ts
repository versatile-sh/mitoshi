import { describe, expect, it } from 'vite-plus/test'
import { job } from '../testViews'
import { headlineOf } from './headline'
import { planOf } from './plan'

const boxes = (...jobs: Parameters<typeof job>[0][]) =>
  planOf(
    jobs.map((j, i) => job({ id: i + 1, ...j })),
    { nodes: [], edges: [] },
  ).boxes

const at = (minute: number) => `2026-12-18T00:0${minute}:00Z`

describe('headlineOf', () => {
  it('names the jobs that set how long a finished run took, in the order they ran', () => {
    const line = headlineOf(
      boxes(
        { name: 'test (linux, 1)', group: 'test', started_at: at(1), critical: true },
        { name: 'test (linux, 2)', group: 'test', started_at: at(1) },
        { name: 'build', started_at: at(0), critical: true },
        { name: 'lint', started_at: at(0) },
      ),
    )
    expect(line).toBe('Longest path: build, then test 1')
  })

  it('counts what still runs and waits while the run goes on', () => {
    const running = { name: 'a', status: 'in_progress' as const, started_at: at(0) }
    const waiting = { name: 'b', status: 'queued' as const }
    expect(headlineOf(boxes(running, { ...running, name: 'c' }, waiting))).toBe('2 jobs running, 1 waiting')
    expect(headlineOf(boxes(running))).toBe('1 job running')
    expect(headlineOf(boxes(waiting))).toBe('1 job waiting')
  })

  it('says first what went wrong, and that instead of the longest path', () => {
    const running = { name: 'a', status: 'in_progress' as const, started_at: at(0) }
    expect(headlineOf(boxes(running), 'b failed.')).toBe('b failed. 1 job running')
    const path = [
      { name: 'a', started_at: at(0), critical: true },
      { name: 'b', started_at: at(1), critical: true },
    ]
    expect(headlineOf(boxes(...path), 'b failed.')).toBe('b failed.')
  })

  it('says how many jobs were not run again, after what went wrong or still runs and before the path', () => {
    const old = { name: 'old', started_at: at(0), kept: true }
    const running = { name: 'a', status: 'in_progress' as const, started_at: at(1) }
    const path = [
      { name: 'a', started_at: at(1), critical: true },
      { name: 'b', started_at: at(2), critical: true },
    ]
    expect(headlineOf(boxes(old, ...path))).toBe('1 job did not run again. Longest path: a, then b')
    expect(headlineOf(boxes(old, ...path), 'b failed.')).toBe('b failed. 1 job did not run again.')
    expect(headlineOf(boxes(old, running))).toBe('1 job running. 1 job did not run again.')
  })

  it('says nothing when one job was the whole path', () => {
    expect(headlineOf(boxes({ name: 'a', started_at: at(0), critical: true }))).toBe('')
    expect(headlineOf([])).toBe('')
  })
})
