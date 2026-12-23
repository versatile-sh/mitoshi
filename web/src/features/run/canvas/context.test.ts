import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../../model/types'
import { thingAt } from '../../context/target'
import { buildChart } from '../chart'
import { job, view } from '../testViews'
import { entriesOf, jobKey, type Entry } from '../timeline'
import { contextOfHit, contextOfPiece, contextOfRow } from './context'
import { planOf } from './plan'
import { stripOf, type Piece } from './strip'

const run = { repo: 'o/r', id: 5, attempt: 2 }

const AT = '2026-12-18T00:00:00Z'

const step = (number: number, duration_s: number): StepView => ({
  number,
  name: `step ${number}`,
  status: 'completed',
  conclusion: 'success',
  started_at: AT,
  duration_s,
  pct_of_job: 0,
  kind: 'test',
})

const lint = job({ id: 7, name: 'lint', started_at: AT, duration_s: 60, step_views: [step(3, 60)] })

const legs = [1, 2].map((id) =>
  job({ id, name: `race (${id})`, group: 'race', started_at: AT, duration_s: 9 }),
)

const [whole] = stripOf(lint, undefined, 0).pieces

const piece = (over: Partial<Piece> = {}): Piece => {
  if (!whole) throw new Error('the job has no piece')
  return { ...whole, ...over }
}

const rows = (): Entry[] => {
  const jobs = [lint, ...legs]
  return entriesOf(buildChart(view(jobs), 0, false), planOf(jobs, { nodes: [], edges: [] }).boxes, {
    groups: { open: [], shut: [] },
    steps: new Set([lint.id]),
  })
}

const of = (address: string | undefined) => (address === undefined ? undefined : thingAt(address))

const box = { x: 0, y: 0, width: 10, height: 10 }

describe('the menu of a row of the timeline', () => {
  it('is about its job, or about its step', () => {
    const found = rows().map((entry) => [entry.type, of(contextOfRow(entry, run))] as const)
    expect(found.find(([type]) => type === 'job')?.[1]).toMatchObject({ kind: 'job', run, job: 7 })
    expect(found.find(([type]) => type === 'step')?.[1]).toMatchObject({ kind: 'step', run, job: 7, step: 3 })
  })

  it('is left to the browser on a matrix', () => {
    const group = rows().find((e) => e.key !== jobKey(lint.id) && e.type === 'group')
    expect(group && contextOfRow(group, run)).toBeUndefined()
    expect(group?.type).toBe('group')
  })
})

describe('the menu of what is drawn', () => {
  it('is about the step of a piece', () => {
    const hit = { on: 'piece', tone: 'work', job: lint, piece: piece(), ...box } as const
    expect(of(contextOfHit(hit, run))).toMatchObject({ kind: 'step', run, job: 7, step: 3 })
  })

  it('is about the job when a piece stands for several steps, and on its wait', () => {
    const several = piece({ steps: [step(1, 0), step(2, 0)] })
    const hit = { on: 'piece', tone: 'work', job: lint, piece: several, ...box } as const
    expect(contextOfPiece(several, 7, run)).toBeUndefined()
    expect(of(contextOfHit(hit, run))).toMatchObject({ kind: 'job', run, job: 7 })
    const wait = { on: 'wait', tone: 'wait', job: lint, seconds: 90, ...box } as const
    expect(of(contextOfHit(wait, run))).toMatchObject({ kind: 'job', run, job: 7 })
  })

  it('is left to the browser on a matrix as a whole', () => {
    expect(contextOfHit({ on: 'group', ...box }, run)).toBeUndefined()
  })
})
