import { useCallback, useMemo } from 'react'
import { readStored, writeStored } from '../../app/persist'
import { readBoard, type Node } from '../../lib/board'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { own } from '../../lib/own'
import { isRecord } from '../../lib/record'
import type { Change } from './BoardPane'
import { STANDARD } from './open'

const KEY = 'mitoshi-board'

type Arranged = { of: string; root: Node }

/** How this browser left the lines and the minimised panels of each dashboard. */
export type Kept = Readonly<Record<string, Arranged>>

const readArranged = (v: unknown): Arranged | null => {
  if (!isRecord(v) || typeof v['of'] !== 'string') return null
  const root = readBoard(v['root'])
  return root ? { of: v['of'], root } : null
}

/** The memory a stored value stands for. The first version held the standard dashboard alone. */
export const readKept = (v: unknown): Kept => {
  const first = readArranged(v)
  if (first) return { [STANDARD]: first }
  if (!isRecord(v)) return {}
  return Object.fromEntries(
    Object.entries(v).flatMap(([id, one]) => {
      const read = readArranged(one)
      return read ? [[id, read] as const] : []
    }),
  )
}

const stored = (): Kept => {
  try {
    return readKept(JSON.parse(readStored(KEY) ?? 'null'))
  } catch {
    return {}
  }
}

const kept = createExternalStore<Kept>(stored())

const keep = (next: Kept): void => {
  kept.set(next)
  writeStored(KEY, JSON.stringify(next))
}

/** Remembers how a dashboard looks here for as long as `base`, the one it was made from, is what is saved. */
export const arrange = (id: string, base: Node, root: Node): void =>
  keep({ ...kept.get(), [id]: { of: JSON.stringify(base), root } })

/** Forgets how a dashboard that is gone was left. */
export const forget = (id: string): void => {
  const { [id]: _gone, ...others } = kept.get()
  keep(others)
}

/** A dashboard as this browser last arranged it. Lines that were pulled and panels that were minimised stay so until another one is saved in its place. */
export const useKeptBoard = (id: string, base: Node): [Node, Change] => {
  const of = useMemo(() => JSON.stringify(base), [base])
  const now = own(useExternalStore(kept), id)
  const change = useCallback<Change>(
    (next) => {
      const was = own(kept.get(), id)
      const from = was?.of === of ? was.root : base
      const root = next(from)
      if (root !== from) arrange(id, base, root)
    },
    [id, of, base],
  )
  return [now?.of === of ? now.root : base, change]
}
