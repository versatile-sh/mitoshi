import {
  memo,
  useLayoutEffect,
  useMemo,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import type { RunView } from '../../../model/types'
import { useExternalStore } from '../../../lib/externalStore'
import { focusedByKeyboard } from '../../../lib/keyboardFocus'
import { usePrefs } from '../../../lib/prefs'
import { Cell, Empty } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { drift, jobs } from '../derive'
import { flipGroup, writeGroups, type Groups } from '../groups'
import { CanvasNode } from './CanvasNode'
import { faceOf, nodesWith, stripsIn } from './fold'
import { headlineOf } from './headline'
import { layoutOf, type Flow, type Gaps, type Layout } from './layout'
import { marksOf } from './legend'
import { Legend } from './Legend'
import { isArrow, jobTowards, spotOf, spotsOf } from './moves'
import { isMoving, keepsNotes, longestOf, nodePieces, sizeOf } from './node'
import { PieceTips } from './PieceTips'
import { NO_PLAN, planOf, type Box } from './plan'
import { createStage } from './stage'
import { cacheCount, stepOfPiece } from './strip'
import { useAddressGroups } from './useAddressGroups'
import { useFilling } from './useFilling'
import { useRunFacts } from './useRunFacts'
import { wirePaths } from './wires'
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

const NOTHING: Layout = { boxes: new Map(), wires: [], width: 0, height: 0 }

type WiresProps = { layout: Layout; live: ReadonlySet<string>; crit: ReadonlySet<string> }

const Wires = memo(({ layout, live, crit }: WiresProps) => {
  const paths = wirePaths(layout.wires, live, crit)
  return (
    <svg className="cv-wires" width={layout.width} height={layout.height} aria-hidden>
      <path className="cv-wire" d={paths.plain} />
      <path className="cv-wire is-crit" d={paths.crit} />
      <path className="cv-wire is-live" d={paths.live} />
    </svg>
  )
})

export type JobCanvasProps = {
  view: RunView
  picked: number | null
  onPick: (job: number, step?: number) => void
  title?: string
  actions?: ReactNode
  groups?: Groups
  onGroups?: (groups: Groups) => void
}

/** The jobs of a run as a graph to move around in: what ran before what, where the time went and what the caches did. A large matrix is folded until its group is open, in the address of the run page unless `groups` holds it. */
export const JobCanvas = ({
  view,
  picked,
  onPick,
  title = TITLE,
  actions,
  groups: held,
  onGroups = writeGroups,
}: JobCanvasProps) => {
  const all = jobs(view)
  const { graph, caches, ready } = useRunFacts(view)
  const [stage] = useState(createStage)
  const [at, setAt] = useState<number | null>(null)
  const flow = useExternalStore(stage.flow)
  const { cacheHits } = usePrefs()

  const inAddress = useAddressGroups()
  const groups = held ?? inAddress

  const plan = useMemo(() => (ready ? planOf(view.jobs ?? [], graph) : NO_PLAN), [ready, view.jobs, graph])
  const folded = useMemo(() => plan.boxes.map((b) => faceOf(b, false)), [plan])
  const opened = useMemo(() => plan.boxes.map((b) => faceOf(b, true)), [plan])
  const faces = useMemo(
    () => folded.map((f, i) => (groups.open.includes(f.id) ? (opened[i] ?? f) : f)),
    [folded, opened, groups],
  )
  const layout = useMemo(
    () =>
      flow === null
        ? NOTHING
        : layoutOf(
            faces.map((f) => sizeOf(f, keepsNotes(f, caches), flow)),
            plan.links,
            GAPS[flow],
            flow,
          ),
    [plan, faces, caches, flow],
  )
  const spots = useMemo(() => spotsOf(faces, layout), [faces, layout])
  const live = useMemo(() => new Set(plan.boxes.filter(isMoving).map((b) => b.id)), [plan])
  const running = plan.boxes.flatMap((b) => b.legs).filter((l) => l.job.status === 'in_progress').length
  const drawn = nodesWith(faces, useFilling(flow === null ? 0 : stripsIn(faces)))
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
      faces.flatMap((f) => {
        const longest = longestOf(f, 0)
        return f.legs.flatMap((l) => nodePieces(f, l.job, caches, 0, longest))
      }),
      [
        ...(path && layout.wires.length > 1 ? (['crit'] as const) : []),
        ...(plan.boxes.some((b) => b.legs.some((l) => (l.job.progress?.eta_s ?? 0) > 0))
          ? (['left'] as const)
          : []),
      ],
    )
  }, [plan, faces, layout, caches, crit])

  useLayoutEffect(
    function layThePicture() {
      stage.lay({ layout, spots, links: plan.links })
    },
    [stage, layout, spots, plan, drawn],
  )
  useLayoutEffect(
    function keepThePickInSight() {
      stage.pick(picked, spotOf(picked, faces, spots))
    },
    [stage, picked, faces, spots],
  )

  const stop = (spotOf(picked ?? at, faces, spots) ?? spots[0])?.job ?? null

  const pieceOf = (id: number, key: number) => {
    const box = faces.find((f) => f.legs.some((l) => l.job.id === id))
    const job = box?.legs.find((l) => l.job.id === id)?.job
    if (!box || !job) return undefined
    return nodePieces(box, job, caches, drift(view, Date.now())).find((p) => p.key === key)
  }

  const press = (e: MouseEvent<HTMLElement>) => {
    if (!(e.target instanceof Element)) return
    const fold = e.target.closest<HTMLElement>('[data-fold]')?.dataset.fold
    if (fold !== undefined) {
      stage.keep(fold)
      onGroups(flipGroup(groups, fold, groups.open.includes(fold)))
      return
    }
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
    ;[...e.currentTarget.querySelectorAll<HTMLElement>(`button[data-job="${next}"]:not([data-fold])`)]
      .at(-1)
      ?.focus({ preventScroll: true })
  }
  const land = (e: FocusEvent<HTMLElement>) => {
    if (!focusedByKeyboard(e.target)) return
    const id = Number(e.target.dataset.job)
    const spot = spots.find((s) => s.job === id)
    if (!spot) return
    setAt(id)
    stage.light(spot.box)
    stage.reveal(spot)
  }
  const hover = (e: PointerEvent<HTMLElement>) => {
    if (e.pointerType === 'touch' || !(e.target instanceof Element)) return
    stage.light(e.target.closest<HTMLElement>('[data-box]')?.dataset.box ?? null)
  }

  const headline = headlineOf(plan.boxes)

  if (all.length === 0)
    return (
      <Cell id="run-canvas" title={title} actions={actions} size="fill">
        <Empty title="No jobs reported yet" />
      </Cell>
    )

  return (
    <Cell
      id="run-canvas"
      title={title}
      meta={headline ? <ClipText tabbable={false}>{headline}</ClipText> : undefined}
      size="fill"
      actions={
        <>
          <ZoomTools zooming={stage.zooming} zoom={stage.zoom} fit={stage.fit} />
          {actions}
        </>
      }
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
            onBlur={() => stage.light(null)}
            onPointerOver={(e) => {
              hover(e)
              tips.onPointerOver(e)
            }}
            onPointerLeave={() => {
              stage.light(null)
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
              <Wires layout={layout} live={live} crit={crit} />
              <span className="cv-veil" data-veil aria-hidden />
              <svg className="cv-wires is-lit" aria-hidden>
                <path className="cv-wire" data-chain />
              </svg>
              <ul className="cv-nodes" aria-label="Jobs in the order they run">
                {faces.map((b, i) => {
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
                      grown={stage.dress}
                      bare={i >= drawn}
                    />
                  ) : null
                })}
              </ul>
            </div>
          </div>
        )}
      </PieceTips>
      <footer className="pane-foot">
        {ready ? (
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
        ) : null}
      </footer>
    </Cell>
  )
}
