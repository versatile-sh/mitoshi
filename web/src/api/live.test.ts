import { describe, expect, it } from 'vite-plus/test'
import { isRunView } from '../model/guards'
import type { RunView } from '../model/types'
import sample from '../../public/demo/run.json'
import { takeView } from './live'

const reportOf = (answer: unknown): RunView => {
  if (!isRunView(answer)) throw new Error('the sample is no report of a run')
  return answer
}

const held = reportOf(sample)

const sent = (rev: number, change: (view: RunView) => void): RunView => {
  const view = structuredClone(held)
  view.rev = rev
  change(view)
  return view
}

const jobsOf = (view: RunView) => view.jobs ?? []

describe('takeView', () => {
  it('keeps the jobs that did not change, so that only the others are drawn again', () => {
    const next = takeView(
      held,
      sent(held.rev + 1, (view) => {
        const [first] = jobsOf(view)
        if (first) first.name = 'renamed'
      }),
    )
    const [first, ...others] = jobsOf(next)
    expect(first?.name).toBe('renamed')
    expect(others.length).toBeGreaterThan(0)
    expect(others.every((job, i) => job === jobsOf(held)[i + 1])).toBe(true)
  })

  it('leaves the report alone when an older one arrives', () => {
    expect(
      takeView(
        held,
        sent(held.rev, () => undefined),
      ),
    ).toBe(held)
  })
})
