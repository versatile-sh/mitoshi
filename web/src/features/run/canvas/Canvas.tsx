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
import { useFonts } from '../../../lib/chart/textWidth'
import { useExternalStore } from '../../../lib/externalStore'
import { focusedByKeyboard } from '../../../lib/keyboardFocus'
import { usePrefs } from '../../../lib/prefs'
import { Cell, Empty } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { isKept } from '../derive'
import { flipGroup, writeGroups, type Groups } from '../groups'
import { tookThen } from '../kept'
import { useSeconds } from '../Moving'
import { CanvasNode } from './CanvasNode'
import { faceOf, nodesWith, stripsIn } from './fold'
import { NO_GRAPH } from './graph'
import { faultsOf, type Faults } from './faults'
import { headlineOf } from './headline'
import { waysOf, type Flow, type Gaps, type Layout } from './layout'
import { marksOf } from './legend'
import { Legend } from './Legend'
import { isArrow, jobTowards, spotOf, spotsOf } from './moves'
import { isMoving, keepsNotes, longestOf, nodePieces, sizeOf } from './node'
import { PieceTips } from './PieceTips'
import { NO_PLAN, pathOf, planOf, type Box } from './plan'
import { firstToRead, readableScale } from './reading'
import { createStage } from './stage'
import { cacheCount, stepOfPiece } from './strip'
import { useAddressGroups } from './useAddressGroups'
import { useFilling } from './useFilling'
import { useRunFacts } from './useRunFacts'
import { wirePaths, type WireLook } from './wires'
import { ZoomTools } from './ZoomTools'
import './canvas.css'

const TITLE = 'What each job waits for'

const CROWD = 8

const GAPS: Record<Flow, Gaps> = {
  across: { across: 72, down: 16, beside: 28 },
  down: { across: 48, down: 28, beside: 20 },
  narrow: { across: 44, down: 14, beside: 20 },
}

const waitsFor = (box: Box, names: ReadonlyMap<string, string>, before: readonly string[]): string => {
  const all = before.flatMap((id) => names.get(id) ?? [])
  return all.length > 0 ? `needs ${all.join(', ')}` : box.legs.length > 0 ? 'starts with the run' : ''
}

const NOTHING: Layout = { boxes: new Map(), wires: [], width: 0, height: 0 }

const whyIdle = ({ id, legs }: Box, { reasons }: Faults, attempt: number): string | undefined => {
  const [leg] = legs
  const isOld = legs.length === 1 && leg !== undefined && isKept(leg.job)
  return reasons.get(id) ?? (isOld ? tookThen(leg.job, attempt) : undefined)
}

type WiresProps = { width: number; height: number; paths: Record<WireLook, string> }

const Wires = memo(({ width, height, paths }: WiresProps) => (
  <svg className="cv-wires" width={width} height={height} aria-hidden>
    <path className="cv-wire" d={paths.plain} />
    <path className="cv-wire is-crit" d={paths.crit} />
    <path className="cv-wire is-live" d={paths.live} />
  </svg>
))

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
  const all = view.jobs ?? []
  const goesOn = view.run.status !== 'completed'
  const { jobs: known, graph, caches, ready } = useRunFacts(view)
  const [stage] = useState(createStage)
  const [at, setAt] = useState<number | null>(null)
  const flow = useExternalStore(stage.flow)
  const { cacheHits } = usePrefs()
  const seconds = useSeconds(view)
  useFonts()

  const inAddress = useAddressGroups()
  const groups = held ?? inAddress

  const plan = useMemo(() => (ready ? planOf(known, graph) : NO_PLAN), [ready, known, graph])
  const faults = useMemo(() => faultsOf(plan), [plan])
  const { attempt } = view.run
  const folded = useMemo(
    () => plan.boxes.map((b) => faceOf(b, false, whyIdle(b, faults, attempt))),
    [plan, faults, attempt],
  )
  const opened = useMemo(
    () => plan.boxes.map((b) => faceOf(b, true, whyIdle(b, faults, attempt))),
    [plan, faults, attempt],
  )
  const faces = useMemo(
    () => folded.map((f, i) => (groups.open.includes(f.id) ? (opened[i] ?? f) : f)),
    [folded, opened, groups],
  )
  const ways = useMemo(
    () =>
      waysOf((way) => faces.map((f) => sizeOf(f, goesOn || keepsNotes(f, caches), way)), plan.links, GAPS),
    [plan, faces, caches, goesOn],
  )
  const layout = flow === null ? NOTHING : ways(flow)
  const least = readableScale(faces, caches)
  const first = useMemo(() => firstToRead(plan.boxes, faults), [plan, faults])
  const kind = `${flow} ${graph === NO_GRAPH ? 'jobs' : 'graph'}`
  const spots = useMemo(() => spotsOf(faces, layout), [faces, layout])
  const live = useMemo(() => new Set(plan.boxes.filter(isMoving).map((b) => b.id)), [plan])
  const running = plan.boxes.flatMap((b) => b.legs).filter((l) => l.job.status === 'in_progress').length
  const drawn = nodesWith(faces, useFilling(flow === null ? 0 : stripsIn(faces)))
  const crit = useMemo(() => pathOf(plan), [plan])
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
  const paths = useMemo(() => wirePaths(layout.wires, live, crit), [layout, live, crit])
  const marks = useMemo(
    () =>
      marksOf(
        faces.flatMap((f) => {
          const longest = longestOf(f, 0)
          return f.legs.flatMap((l) => nodePieces(f, l.job, caches, 0, longest))
        }),
        [
          ...(paths.crit !== '' && layout.wires.length > 1 ? (['crit'] as const) : []),
          ...(plan.boxes.some((b) => b.legs.some((l) => (l.job.progress?.eta_s ?? 0) > 0))
            ? (['left'] as const)
            : []),
        ],
      ),
    [plan, faces, layout, caches, paths],
  )

  useLayoutEffect(
    function layThePicture() {
      stage.lay({ layout, spots, links: plan.links, reading: { least, first, kind }, ways })
    },
    [stage, layout, spots, plan, least, first, kind, ways, drawn],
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
    return nodePieces(box, job, caches, seconds()).find((p) => p.key === key)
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

  const headline = headlineOf(plan.boxes, faults.line)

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
              <Wires width={layout.width} height={layout.height} paths={paths} />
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
            hits={
              caches
                ? cacheCount(
                    caches,
                    all.map((j) => j.id),
                  ).hit
                : null
            }
          />
        ) : null}
      </footer>
    </Cell>
  )
}
