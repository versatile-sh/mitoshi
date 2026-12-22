import type { E2EStep } from './types'

type Nested = Pick<E2EStep, 'depth' | 'failed'>

/** One step with its place in the list and the steps that are part of it. */
export type StepNode<T extends Nested = E2EStep> = { at: number; step: T; inner: StepNode<T>[] }

/** The flat list as a tree: a step is part of the nearest one before it that is less deep. */
export const stepTree = <T extends Nested>(steps: readonly T[]): StepNode<T>[] => {
  const top: StepNode<T>[] = []
  const line: StepNode<T>[] = []
  steps.forEach((step, at) => {
    const node: StepNode<T> = { at, step, inner: [] }
    while ((line.at(-1)?.step.depth ?? -1) >= step.depth) line.pop()
    const holder = line.at(-1)
    if (holder) holder.inner.push(node)
    else top.push(node)
    line.push(node)
  })
  return top
}

/** How many steps are inside this one, at any depth. */
export const innerCount = (node: StepNode<Nested>): number =>
  node.inner.reduce((n, i) => n + 1 + innerCount(i), 0)

const holdsFailure = (node: StepNode<Nested>): boolean =>
  node.inner.some((i) => i.step.failed || holdsFailure(i))

const nextIn = (nodes: readonly StepNode<Nested>[]): StepNode<Nested> | undefined =>
  nodes.find((n) => n.step.failed) ?? nodes.find(holdsFailure)

const pathIn = (nodes: readonly StepNode<Nested>[]): number[] => {
  const next = nextIn(nodes)
  return next ? [next.at, ...pathIn(next.inner)] : []
}

const rowsIn = (nodes: readonly StepNode<Nested>[]): number => {
  const next = nextIn(nodes)
  return next ? nodes.indexOf(next) + (holdsFailure(next) ? 1 + rowsIn(next.inner) : 0) : 0
}

/** The places in the list of the steps that lead to the first one that failed by itself, outermost first; empty when none failed. */
export const failedPath = (steps: readonly Nested[]): number[] => pathIn(stepTree(steps))

/** How many rows stand above the first step that failed by itself while only the way to it is open. */
export const rowsAboveFailure = (steps: readonly Nested[]): number => rowsIn(stepTree(steps))
