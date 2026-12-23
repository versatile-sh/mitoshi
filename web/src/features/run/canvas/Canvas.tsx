import {
  memo,
  useDeferredValue,
  useLayoutEffect,
  useMemo,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
} from 'react'
import type { RunKey } from '../../../api/api'
import type { RunView } from '../../../model/types'
import { useExternalStore } from '../../../lib/externalStore'
import { focusedByKeyboard } from '../../../lib/keyboardFocus'
import { usePrefs } from '../../../lib/prefs'
import { Cell, Empty } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import type { RunCaches } from '../../performance/cacheUses'
import { drift, jobs } from '../derive'
import { CanvasNode } from './CanvasNode'
import { NO_GRAPH } from './graph'
import { useRunGraphQuery } from './graphApi'
import { headlineOf } from './headline'
import { layoutOf, type Flow, type Gaps, type Layout, type Wire } from './layout'
import { marksOf } from './legend'
import { Legend } from './Legend'
import { isArrow, jobTowards, spotsOf } from './moves'
import { isMoving, keepsNotes, longestOf, nodePieces, sizeOf } from './node'
import { PieceTips } from './PieceTips'
import { chainOf, planOf, type Box } from './plan'
import { createStage } from './stage'
import { cacheCount, stepOfPiece } from './strip'
import { useRunCaches } from './useRunCaches'
import { ZoomTools } from './ZoomTools'
import './canvas.css'

const TITLE = 'What each job waits for'

const CROWD = 8

const GAPS: Record<Flow, Gaps> = {
  across: { across: 84, down: 16, beside: 28 },
  down: { across: 52, down: 14, beside: 20 },
}

const waitsFor = (box: Box, names: ReadonlyMap<string, string>, before: readonly string[]): string => {
  const all = before.flatMap((id) => names.get(id) ?? [])
  return all.length > 0 ? `after ${all.join(', ')}` : box.legs.length > 0 ? 'starts with the run' : ''
}

const Wires = memo(
  ({
    layout,
    live,
    crit,
    chain,
  }: {
    layout: Layout
    live: ReadonlySet<string>
    crit: ReadonlySet<string>
    chain: ReadonlySet<string> | null
  }) => {
    const look = (w: Wire): string => {
      const from = [...w.from]
      const lit = chain?.has(w.to) === true && from.some((id) => chain.has(id))
      return [
        'cv-wire',
        live.has(w.to) ? 'is-live' : '',
        crit.has(w.to) && from.some((id) => crit.has(id)) ? 'is-crit' : '',
        lit ? 'is-lit' : '',
        chain && !lit ? 'is-dim' : '',
      ]
        .filter(Boolean)
        .join(' ')
    }
    return (
      <svg className="cv-wires" width={layout.width} height={layout.height} aria-hidden>
        {layout.wires.map((w) => (
          <path key={w.id} className={look(w)} d={w.path} />
        ))}
      </svg>
    )
  },
)

export type JobCanvasProps = {
  view: RunView
  picked: number | null
  onPick: (job: number, step?: number) => void
}

const runKey = (view: RunView): RunKey => ({
  repo: view.run.repo,
  id: view.run.id,
  attempt: view.run.attempt,
})

const useCaches = (view: RunView): RunCaches | undefined => useRunCaches(runKey(view))

/** The jobs of a run as a graph to move around in: what ran before what, where the time went and what the caches did. */
export const JobCanvas = ({ view, picked, onPick }: JobCanvasProps) => {
  const all = jobs(view)
  const caches = useCaches(view)
  const { data: graph = NO_GRAPH } = useRunGraphQuery({ ...runKey(view), jobs: all.length })
  const [stage] = useState(createStage)
  const [over, setOver] = useState<string | null>(null)
  const [at, setAt] = useState<number | null>(null)
  const near = useDeferredValue(over)
  const flow = useExternalStore(stage.flow)
  const { cacheHits } = usePrefs()

  const plan = useMemo(() => planOf(view.jobs ?? [], graph), [view.jobs, graph])
  const layout = useMemo(
    () =>
      layoutOf(
        plan.boxes.map((b) => sizeOf(b, keepsNotes(b, caches), flow)),
        plan.links,
        GAPS[flow],
        flow,
      ),
    [plan, caches, flow],
  )
  const spots = useMemo(() => spotsOf(plan.boxes, layout), [plan, layout])
  const chain = useMemo(() => (near === null ? null : chainOf(plan.links, near)), [plan, near])
  const live = useMemo(() => new Set(plan.boxes.filter(isMoving).map((b) => b.id)), [plan])
  const running = plan.boxes.flatMap((b) => b.legs).filter((l) => l.job.status === 'in_progress').length
  const crit = useMemo(
    () => new Set(plan.boxes.filter((b) => b.legs.some((l) => l.job.critical)).map((b) => b.id)),
    [plan],
  )
  const after = useMemo(() => {
    const names = new Map(plan.boxes.map((b) => [b.id, b.name]))
    return new Map(
      plan.boxes.map((b) => [
        b.id,
        waitsFor(
          b,
          names,
          plan.links.filter((l) => l.to === b.id).map((l) => l.from),
        ),
      ]),
    )
  }, [plan])
  const marks = useMemo(() => {
    const path = layout.wires.some((w) => crit.has(w.to) && [...w.from].some((id) => crit.has(id)))
    return marksOf(
      plan.boxes.flatMap((b) => {
        const longest = longestOf(b, 0)
        return b.legs.flatMap((l) => nodePieces(b, l.job, caches, 0, longest))
      }),
      [
        ...(path && layout.wires.length > 1 ? (['crit'] as const) : []),
        ...(plan.boxes.some((b) => b.legs.some((l) => (l.job.progress?.eta_s ?? 0) > 0))
          ? (['left'] as const)
          : []),
      ],
    )
  }, [plan, layout, caches, crit])

  useLayoutEffect(
    function layThePicture() {
      stage.content({ width: layout.width, height: layout.height })
    },
    [stage, layout.width, layout.height],
  )
  useLayoutEffect(
    function keepThePickInSight() {
      stage.hold(picked !== null)
      const spot = spots.find((s) => s.job === picked)
      if (spot) stage.reveal(spot)
    },
    [stage, picked, spots],
  )

  const stop = picked ?? at ?? spots[0]?.job ?? null

  const pieceOf = (id: number, key: number) => {
    const box = plan.boxes.find((b) => b.legs.some((l) => l.job.id === id))
    const job = box?.legs.find((l) => l.job.id === id)?.job
    if (!box || !job) return undefined
    return nodePieces(box, job, caches, drift(view, Date.now())).find((p) => p.key === key)
  }

  const press = (e: MouseEvent<HTMLElement>) => {
    if (!(e.target instanceof Element)) return
    const job = e.target.closest<HTMLElement>('[data-job]')
    if (!job) return
    const id = Number(job.dataset.job)
    const piece = e.target.closest<HTMLElement>('[data-piece]')
    onPick(id, piece ? stepOfPiece(pieceOf(id, Number(piece.dataset.piece))) : undefined)
  }
  const move = (e: KeyboardEvent<HTMLElement>) => {
    if (!isArrow(e.key) || e.ctrlKey || e.metaKey || e.altKey || !(e.target instanceof HTMLElement)) return
    const id = Number(e.target.closest<HTMLElement>('[data-job]')?.dataset.job)
    if (!id) return
    e.preventDefault()
    const next = jobTowards(id, e.key, spots, plan.links)
    setAt(next)
    ;[...e.currentTarget.querySelectorAll<HTMLElement>(`button[data-job="${next}"]`)]
      .at(-1)
      ?.focus({ preventScroll: true })
  }
  const land = (e: FocusEvent<HTMLElement>) => {
    if (!focusedByKeyboard(e.target)) return
    const id = Number(e.target.dataset.job)
    const spot = spots.find((s) => s.job === id)
    if (!spot) return
    setAt(id)
    setOver(spot.box)
    stage.reveal(spot)
  }
  const hover = (e: PointerEvent<HTMLElement>) => {
    if (e.pointerType === 'touch' || !(e.target instanceof Element)) return
    setOver(e.target.closest<HTMLElement>('[data-box]')?.dataset.box ?? null)
  }

  const headline = headlineOf(plan.boxes)

  if (all.length === 0)
    return (
      <Cell id="run-canvas" title={TITLE} size="fill">
        <Empty title="No jobs reported yet" />
      </Cell>
    )

  return (
    <Cell
      id="run-canvas"
      title={TITLE}
      meta={headline ? <ClipText tabbable={false}>{headline}</ClipText> : undefined}
      size="fill"
      actions={<ZoomTools zooming={stage.zooming} zoom={stage.zoom} fit={stage.fit} />}
      menu={{ data: { boxes: plan.boxes.map((b) => b.name), links: plan.links } }}
    >
      <PieceTips pieceOf={pieceOf}>
        {(tips) => (
          <div
            className="cv-stage"
            data-hits={cacheHits}
            ref={stage.attach}
            onClick={press}
            onKeyDown={move}
            onFocus={land}
            onBlur={() => setOver(null)}
            onPointerOver={(e) => {
              hover(e)
              tips.onPointerOver(e)
            }}
            onPointerLeave={() => {
              setOver(null)
              tips.onPointerLeave()
            }}
            onPointerDown={tips.onPointerDown}
          >
            <div
              className="cv-world"
              data-world
              data-crowd={running > CROWD || undefined}
              style={{ inlineSize: layout.width, blockSize: layout.height }}
            >
              <span className="cv-dots" data-dots aria-hidden />
              <Wires layout={layout} live={live} crit={crit} chain={chain} />
              <ul className="cv-nodes" aria-label="Jobs in the order they run">
                {plan.boxes.map((b) => {
                  const place = layout.boxes.get(b.id)
                  return place ? (
                    <CanvasNode
                      key={b.id}
                      box={b}
                      at={place}
                      caches={caches}
                      going={b.legs.some((l) => l.job.status !== 'completed') ? view : null}
                      picked={picked !== null && b.legs.some((l) => l.job.id === picked) ? picked : null}
                      stop={stop !== null && b.legs.some((l) => l.job.id === stop) ? stop : null}
                      after={after.get(b.id) ?? ''}
                      dim={chain !== null && !chain.has(b.id)}
                    />
                  ) : null
                })}
              </ul>
            </div>
          </div>
        )}
      </PieceTips>
      <footer className="pane-foot">
        <Legend
          marks={marks}
          hits={{
            count: caches
              ? cacheCount(
                  caches,
                  all.map((j) => j.id),
                ).hit
              : null,
            pending: (caches?.pending ?? 0) > 0,
          }}
        />
      </footer>
    </Cell>
  )
}
