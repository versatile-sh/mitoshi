import type { E2EStep } from './types'

type Nested = Pick<E2EStep, 'depth' | 'failed'>

const holdsFailure = (steps: readonly Nested[], at: number): boolean => {
  const depth = steps[at]?.depth ?? 0
  const inner = steps.slice(at + 1)
  const end = inner.findIndex((s) => s.depth <= depth)
  return (end === -1 ? inner : inner.slice(0, end)).some((s) => s.failed)
}

/** The places in the list of the steps that lead to the first one that failed by itself, outermost first; empty when none failed. */
export const failedPath = (steps: readonly Nested[]): number[] => {
  const at = steps.findIndex((s, i) => s.failed && !holdsFailure(steps, i))
  const path: number[] = []
  let depth = Infinity
  for (let i = at; i >= 0; i -= 1) {
    const step = steps[i]
    if (!step || step.depth >= depth) continue
    path.unshift(i)
    depth = step.depth
  }
  return path
}
