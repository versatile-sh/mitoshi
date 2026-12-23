import { useCallback, useMemo } from 'react'
import { readStored, writeStored } from '../../app/persist'
import { readBoard, type Node } from '../../lib/board'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { isRecord } from '../../lib/record'
import type { Change } from './BoardPane'

const KEY = 'mitoshi-board'

type Kept = { of: string; root: Node }

const readKept = (): Kept | null => {
  try {
    const v: unknown = JSON.parse(readStored(KEY) ?? 'null')
    if (!isRecord(v) || typeof v['of'] !== 'string') return null
    const root = readBoard(v['root'])
    return root ? { of: v['of'], root } : null
  } catch {
    return null
  }
}

const kept = createExternalStore<Kept | null>(readKept())

/** The board everybody gets, as this browser last arranged it. Lines that were pulled and panels that were minimised stay so until the board itself is another one. */
export const useKeptBoard = (base: Node): [Node, Change] => {
  const of = useMemo(() => JSON.stringify(base), [base])
  const now = useExternalStore(kept)
  const change = useCallback<Change>(
    (next) => {
      const was = kept.get()
      const from = was?.of === of ? was.root : base
      const root = next(from)
      if (root === from) return
      const made = { of, root }
      kept.set(made)
      writeStored(KEY, JSON.stringify(made))
    },
    [of, base],
  )
  return [now?.of === of ? now.root : base, change]
}
