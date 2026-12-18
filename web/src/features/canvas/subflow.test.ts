import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../model/types'
import { chainOf, foldId, foldsWith, stepId, stepLabel, subFlowOf } from './subflow'

const step = (
  number: number,
  duration_s: number,
  over: Partial<StepView> = {},
  extra: Record<string, unknown> = {},
): StepView =>
  Object.assign(
    {
      number,
      name: `step ${number}`,
      status: 'completed' as const,
      conclusion: 'success' as const,
      duration_s,
      pct_of_job: 0,
      kind: 'other' as const,
    },
    over,
    extra,
  )

const job = (steps: StepView[]): JobView => ({
  id: 7,
  name: 'j',
  status: 'completed',
  created_at: '2026-12-18T00:00:00Z',
  queue_s: 0,
  duration_s: 30,
  offset_s: 0,
  critical: false,
  billed_min: 1,
  step_views: steps,
})

describe('chainOf', () => {
  const steps = [step(1, 1), step(2, 12), step(3, 0), step(4, 1), step(5, 0)]

  it('folds a run of quick steps and keeps a lone one as a card', () => {
    const chain = chainOf('n', job(steps), [], new Set())
    expect(chain.map((c) => c.kind)).toEqual(['step', 'step', 'fold'])
    const fold = chain[2]
    expect(fold?.id).toBe(foldId('n', 3))
    expect(fold?.kind === 'fold' ? fold.steps.map((s) => s.number) : []).toEqual([3, 4, 5])
  })

  it('shows the steps of an opened fold one by one', () => {
    const chain = chainOf('n', job(steps), [], new Set([3]))
    expect(chain.map((c) => c.id)).toEqual([1, 2, 3, 4, 5].map((n) => stepId('n', n)))
  })

  it('never folds a failed or running step', () => {
    const chain = chainOf(
      'n',
      job([
        step(1, 0),
        step(2, 0, { conclusion: 'failure' }),
        step(3, 0),
        step(4, 0, { status: 'in_progress' }),
      ]),
      [],
      new Set(),
    )
    expect(chain.every((c) => c.kind === 'step')).toBe(true)
  })

  it('finds the fold that hides a step', () => {
    const chain = chainOf('n', job(steps), [], new Set())
    expect(foldsWith(chain, 4, new Set())).toEqual(new Set([3]))
    expect(foldsWith(chain, 2, new Set())).toEqual(new Set())
  })
})

describe('subFlowOf', () => {
  it('gives only the open step a profile height', () => {
    const profiled = step(
      2,
      40,
      {},
      { profile: { procs: [], tasks: [{ name: 'a', kind: 'package', duration_s: 3, status: 'success' }] } },
    )
    const chain = chainOf('n', job([step(1, 5), profiled]), [], new Set())
    const closed = subFlowOf('n', chain, null, 'right')
    expect(closed.steps.map((s) => s.profileH)).toEqual([null, null])
    const open = subFlowOf('n', chain, 2, 'down')
    expect(open.dir).toBe('down')
    expect(open.steps[0]?.profileH).toBeNull()
    expect(open.steps[1]?.profileH).toBeGreaterThan(0)
  })
})

describe('stepLabel', () => {
  it('drops the action pin and the Run prefix', () => {
    const sha = '3d3c42e5aac5ba805825da76410c181273ba90b1'
    expect(stepLabel(`Run actions/checkout@${sha}`)).toBe('actions/checkout')
    expect(stepLabel(`Post Run actions/setup-go@${sha}`)).toBe('Post actions/setup-go')
    expect(stepLabel('Set up job')).toBe('Set up job')
  })
})
