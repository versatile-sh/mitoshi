import { useState, type PointerEvent } from 'react'
import { plural } from '../../lib/format'
import { usePrefs } from '../../lib/prefs'
import { sum } from '../../lib/stats'
import { Tooltip } from '../../ui'
import { slotTitle, type HistoryWindow, type RepoHistory } from './history'

const W = 100
const H = 20
const LEAST = 2
const FILLED = 0.72

const bar = (x: number, top: number, w: number, foot: number): string =>
  `M${x.toFixed(2)} ${top.toFixed(2)}h${w.toFixed(2)}V${foot.toFixed(2)}h-${w.toFixed(2)}Z`

type Paths = { passed: string; failed: string; none: string }

/** The bars of a history as three shapes: what passed stands on what failed, and a slot with no run is a line at the foot. */
export const barPaths = ({ from = 0, finished, failed }: RepoHistory): Paths => {
  const most = Math.max(1, ...finished)
  const slot = W / Math.max(1, finished.length)
  const w = slot * FILLED
  const tall = (n: number): number => (n > 0 ? Math.max(LEAST, (n / most) * H) : 0)
  const out: Paths = { passed: '', failed: '', none: '' }
  finished.forEach((n, i) => {
    if (i < from) return
    const x = i * slot + (slot - w) / 2
    const bad = tall(failed[i] ?? 0)
    const all = Math.max(tall(n), bad)
    if (n === 0) out.none += bar(x, H - 1, w, H)
    if (bad > 0) out.failed += bar(x, H - bad, w, H)
    if (all > bad) out.passed += bar(x, H - all, w, H - bad)
  })
  return out
}

const summary = (history: RepoHistory): string =>
  `${plural(sum(history.finished), 'finished run')}, ${sum(history.failed)} failed`

const readSlot = (history: RepoHistory, i: number): string => {
  if (i < (history.from ?? 0)) return 'older runs are not held'
  const n = history.finished[i] ?? 0
  return n === 0 ? 'no run' : `${plural(n, 'run')}, ${history.failed[i] ?? 0} failed`
}

/** The finished runs of a repository slot by slot, the failed ones at the foot in red. Every row has the same slots, so the bars of two rows stand under each other. */
export const RunBars = ({ history, window }: { history: RepoHistory; window: HistoryWindow }) => {
  const { timezone } = usePrefs()
  const [at, setAt] = useState<number | null>(null)
  const n = history.finished.length
  const { passed, failed, none } = barPaths(history)
  const read = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    setAt(Math.min(n - 1, Math.max(0, Math.floor(((e.clientX - box.left) / Math.max(1, box.width)) * n))))
  }
  return (
    <Tooltip
      title={at === null ? summary(history) : slotTitle(window, at, timezone)}
      {...(at === null ? {} : { description: readSlot(history, at) })}
    >
      {(bind) => (
        <span
          className="rl-bars"
          onPointerEnter={(e) => {
            read(e)
            bind.onPointerEnter(e)
          }}
          onPointerMove={read}
          onPointerLeave={bind.onPointerLeave}
        >
          <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={summary(history)}>
            {at === null ? null : <rect className="rl-at" x={(at * W) / n} y={0} width={W / n} height={H} />}
            <path className="rl-none" d={none} />
            <path className="rl-passed" d={passed} />
            <path className="rl-failed" d={failed} />
          </svg>
        </span>
      )}
    </Tooltip>
  )
}
