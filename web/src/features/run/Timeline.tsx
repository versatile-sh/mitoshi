import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import { flushSync } from 'react-dom'
import { useFonts } from '../../lib/chart/textWidth'
import { duration } from '../../lib/format'
import { focusedByKeyboard } from '../../lib/keyboardFocus'
import { usePrefs } from '../../lib/prefs'
import type { RunView } from '../../model/types'
import { Cell, Empty, Switch } from '../../ui'
import { byKeyboard, CONTEXT } from '../context/target'
import { ClipText } from '../fleet/ClipText'
import { contextOfHit, contextOfRow } from './canvas/context'
import { faultsOf, reasonsByJob } from './canvas/faults'
import { headlineOf } from './canvas/headline'
import { waitShows, type Scene } from './canvas/ink'
import { marksOf } from './canvas/legend'
import { Legend } from './canvas/Legend'
import { momentsOf } from './canvas/moments'
import { PieceTips, type Tip, type TipHands } from './canvas/PieceTips'
import { NO_PLAN, planOf, ranPlanOf } from './canvas/plan'
import { cacheCount, pieceText, stepOfPiece, type CacheCount, type Piece } from './canvas/strip'
import { TimeName, wordsOf } from './canvas/TimeNames'
import { TimePlot } from './canvas/TimePlot'
import { isWhole } from './canvas/heldRows'
import { TimeRows } from './canvas/TimeRows'
import { createTimeStage, type TimeStage, type Under } from './canvas/timeStage'
import { causeOfWait } from './canvas/words'
import { useAddressGroups } from './canvas/useAddressGroups'
import { useRunFacts } from './canvas/useRunFacts'
import { ZoomTools } from './canvas/ZoomTools'
import { isFailed, isWaiting, wallOf } from './derive'
import { flipGroup, writeGroups, type Groups } from './groups'
import { Moving, useSeconds } from './Moving'
import {
  entriesOf,
  groupKey,
  jobKey,
  laneOpen,
  needOf,
  rowOf,
  rowTowards,
  stopsOf,
  stretchOf,
  tabStopOf,
  widthOfNames,
  type Entry,
} from './timeline'
import './parts.css'
import './timeline.css'

const NO_STEPS: ReadonlySet<number> = new Set()

const AT_FIRST = { groups: { open: [], shut: [] }, steps: NO_STEPS }

const NO_CACHES: CacheCount = { hit: 0, miss: 0, first: null, firstHit: null }

const USUAL_WIDTH = 1000

const isLow = (row: HTMLElement | null | undefined): boolean =>
  ['name', 'mark', 'block'].includes(row?.dataset['say'] ?? '')

const rowUnder = (target: EventTarget | null): HTMLElement | null =>
  target instanceof Element ? target.closest<HTMLElement>('[data-row]') : null

type Words = { title: string; text: string }

const tipOf = (at: Under | null, wordsOfRow: (entry: Entry) => Words): Tip | null => {
  if (!at) return null
  const { entry, low, hit, box } = at
  if (low) return { key: entry.key, box, ...wordsOfRow(entry) }
  if (!hit) return null
  if (hit.on === 'group')
    return { key: entry.key, box, title: wordsOfRow(entry).title, text: 'Click to see each job' }
  const { name, id } = hit.job
  if (hit.on === 'wait') {
    const title = `${isWaiting(hit.job) ? 'Waiting' : 'Waited'} ${duration(hit.seconds)} ${causeOfWait(hit.job)}`
    return { key: `${id} wait`, box, title, text: name }
  }
  const { title, text } = pieceText(hit.piece)
  const words = entry.type === 'group' ? { title: name, text: `${title} · ${text}` } : { title, text }
  return { key: `${id} ${hit.piece.key}`, box, ...words }
}

const isAim = ({ entry, low, hit }: Under): boolean =>
  low || (hit !== null && (entry.type === 'group' || hit.on !== 'wait'))

type Press = MouseEvent<HTMLElement> | PointerEvent<HTMLElement>

const isByKeyboard = (e: Press): boolean =>
  byKeyboard({
    button: e.button,
    ctrlKey: e.ctrlKey,
    pointerType: 'pointerType' in e.nativeEvent ? e.nativeEvent.pointerType : '',
  })

/** Moves on from a row with the keys; `reach` gives the next one an element where it has none. */
const moveOn = (e: KeyboardEvent<HTMLElement>, entries: readonly Entry[], reach: (key: string) => void) => {
  const target = e.target
  if (!(target instanceof HTMLElement) || !target.matches('[data-tl-focus]')) return
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  const open = target.dataset['tlOpen']
  if ((e.key === 'ArrowRight' && open === 'false') || (e.key === 'ArrowLeft' && open === 'true')) {
    e.preventDefault()
    const fold = target.closest('[data-row]')?.querySelector<HTMLElement>('[data-fold]')
    ;(fold ?? target).click()
    return
  }
  const from = entries.findIndex((x) => x.key === target.dataset['tlKey'])
  const next = entries[rowTowards(e.key, from, entries.length) ?? -1]
  if (!next) return
  e.preventDefault()
  reach(next.key)
  e.currentTarget.querySelector<HTMLElement>(`[data-tl-key="${CSS.escape(next.key)}"]`)?.focus()
}

type DrawingProps = { stage: TimeStage; sceneAt: (drift: number) => Scene; drift: number }

const Drawing = ({ stage, sceneAt, drift: seconds }: DrawingProps) => {
  const scene = useMemo(() => sceneAt(seconds), [sceneAt, seconds])
  useLayoutEffect(
    function drawWhatThePageKnows() {
      stage.draw(scene)
    },
    [stage, scene],
  )
  return null
}

export type TimelineProps = {
  view: RunView
  selected: number | null
  onSelect: (id: number, step?: number) => void
  withQueue: boolean
  onQueue: (on: boolean) => void
  /** Reads what the caches did from the job logs, all of a finished run in one request to GitHub, once. */
  withCaches?: boolean
  title?: string
  actions?: ReactNode
  groups?: Groups
  onGroups?: (groups: Groups) => void
}

/** The jobs of a run on one time axis, from all of them on one screen to single seconds of one: a matrix folds, a job opens its steps, a piece opens its log. Its open groups live in the address of the run page unless `groups` holds them. */
export const Timeline = ({
  view,
  selected,
  onSelect,
  withQueue,
  onQueue,
  withCaches = false,
  title = 'When each job ran',
  actions,
  groups: held,
  onGroups = writeGroups,
}: TimelineProps) => {
  const inAddress = useAddressGroups()
  const groups = held ?? inAddress
  const [stage] = useState(createTimeStage)
  const [steps, setSteps] = useState<ReadonlySet<number>>(NO_STEPS)
  const [remembered, setRemembered] = useState<string | null>(null)
  const count = (view.jobs ?? []).length
  const { jobs, graph, caches, ready } = useRunFacts(view, withCaches)

  const plan = useMemo(() => planOf(jobs, graph), [jobs, graph])
  const ran = useMemo(() => ranPlanOf(plan, jobs, graph), [plan, jobs, graph])
  const { boxes } = ready ? ran : NO_PLAN
  const faults = useMemo(() => faultsOf(plan), [plan])
  const why = useMemo(() => reasonsByJob(plan.boxes, faults), [plan, faults])
  const fonts = useFonts()
  const side = useMemo(() => widthOfNames(ran.boxes), [ran])
  const momentAt = useMemo(() => momentsOf(view, caches, withQueue), [view, caches, withQueue])
  const { chart, strips } = useMemo(() => momentAt(0), [momentAt])
  const rows = [...chart.rows.values()]
  const atFirst = useMemo(() => entriesOf(chart, boxes, AT_FIRST).map(needOf), [chart, boxes])
  const entries = useMemo(() => entriesOf(chart, boxes, { groups, steps }), [chart, boxes, groups, steps])
  const sceneAt = useCallback(
    (seconds: number): Scene => {
      const now = momentAt(seconds)
      const seen = seconds === 0 ? entries : entriesOf(now.chart, boxes, { groups, steps })
      return {
        entries: seen,
        atFirst,
        strips: now.strips,
        path: stopsOf(now.chart, seen),
        span: now.chart.span,
        now: now.chart.now,
        waits: withQueue,
        why,
        picked: selected,
        fonts,
      }
    },
    [momentAt, entries, atFirst, boxes, groups, steps, withQueue, why, selected, fonts],
  )
  const counts = useMemo(
    () =>
      new Map(
        boxes.flatMap((b) => {
          const ids = b.legs.map((l) => l.job.id)
          return [
            [groupKey({ key: b.id }), cacheCount(caches, ids)] as const,
            ...ids.map((id) => [jobKey(id), cacheCount(caches, [id])] as const),
          ]
        }),
      ),
    [boxes, caches],
  )
  const marks = marksOf(
    [...strips.values()].flatMap((s) => s.pieces),
    [
      ...(withQueue && rows.some((r) => waitShows(r, USUAL_WIDTH / chart.span)) ? (['wait'] as const) : []),
      ...(rows.some((r) => r.etaTo > r.runTo) ? (['left'] as const) : []),
      ...(stopsOf(chart, entries).length > 0 ? (['crit'] as const) : []),
      ...(chart.now === null ? [] : (['now'] as const)),
    ],
  )
  const { cacheHits } = usePrefs()
  const seconds = useSeconds(view)
  const known = caches ? cacheCount(caches, [...chart.rows.keys()]).hit : null
  const hits = withCaches ? known : undefined
  const headline = ready ? headlineOf(plan.boxes, faults.line) : ''
  const tabStop = tabStopOf(entries, remembered, selected)
  const pickedRow = rowOf(entries, selected)
  const wall = chart.now === null ? wallOf(view, 0) : 0

  const whyOf = (entry: Entry): string | undefined =>
    entry.type === 'job' ? why.get(entry.job.id) : undefined
  const wordsOfRow = (entry: Entry | undefined): Words =>
    entry
      ? wordsOf(entry, counts.get(entry.key) ?? NO_CACHES, seconds(), wall, whyOf(entry))
      : { title: '', text: '' }
  const pieceOf = (job: number, piece: number): Piece | undefined =>
    strips.get(job)?.pieces.find((p) => p.key === piece)
  const flipSteps = (id: number) => {
    setRemembered(jobKey(id))
    setSteps((prev) => {
      const next = new Set(prev)
      if (!next.delete(id)) next.add(id)
      return next
    })
  }
  const flip = (groupRow: string) => {
    const entry = entries.find((e) => e.key === groupRow)
    if (entry?.type === 'group') onGroups(flipGroup(groups, entry.lane.key, laneOpen(groups, entry.lane)))
  }
  const bringIn = (row: string | undefined) => {
    const stretch = stretchOf(entries.find((e) => e.key === row))
    if (stretch) stage.bring(stretch)
  }
  const openPiece = (job: number, piece: Piece | undefined) => {
    const start = chart.rows.get(job)?.runFrom ?? 0
    if (piece) stage.bring({ from: start + piece.from, to: start + piece.from + piece.seconds })
    onSelect(job, stepOfPiece(piece))
  }
  const pressDrawing = ({ entry, low, hit }: Under) => {
    if (entry.type === 'group') {
      if (low || hit) flip(entry.key)
    } else if (hit?.on === 'piece' && !low) openPiece(hit.job.id, hit.piece)
    else if (low) onSelect(entry.job.id, entry.type === 'step' ? entry.bar.number : undefined)
  }
  const press = (e: MouseEvent<HTMLElement>) => {
    if (!(e.target instanceof Element)) return
    const el = e.target.closest<HTMLElement>('[data-fold], [data-group], [data-pick], [data-piece]')
    if (!el) {
      const at = stage.under(e)
      if (at) pressDrawing(at)
      return
    }
    const { fold, group, pick, step, piece, job } = el.dataset
    if (fold !== undefined) flipSteps(Number(fold))
    else if (group !== undefined) flip(group)
    else if (pick !== undefined) {
      bringIn(rowUnder(el)?.dataset['row'])
      onSelect(Number(pick), step === undefined ? undefined : Number(step))
    } else openPiece(Number(job), pieceOf(Number(job), Number(piece)))
  }
  const land = (e: FocusEvent<HTMLElement>, tips: TipHands) => {
    const row = e.target.dataset['tlKey']
    if (row === undefined) return
    setRemembered(row)
    if (!focusedByKeyboard(e.target)) return
    bringIn(row)
    const entry = entries.find((x) => x.key === row)
    if (isLow(rowUnder(e.target)) || (entry?.type === 'job' && isFailed(entry.job)))
      tips.focus(wordsOfRow(entry), e)
  }
  const aim = (e: PointerEvent<HTMLElement>, tips: TipHands) => {
    const el = e.currentTarget
    if (el.dataset['dragging'] !== undefined) return
    const at = stage.under(e)
    el.toggleAttribute('data-aim', at !== null && isAim(at))
    tips.point(tipOf(at, wordsOfRow), e)
  }
  const nameThing = (e: Press) => {
    const row = rowUnder(e.target)
    const entry = entries.find((x) => x.key === row?.dataset['row'])
    if (!row || !entry) return
    const at = isByKeyboard(e) ? null : stage.under(e)
    const hit = at?.low ? null : at?.hit
    const address = (hit && contextOfHit(hit, view.run)) ?? contextOfRow(entry, view.run)
    if (address === undefined) row.removeAttribute(CONTEXT)
    else row.setAttribute(CONTEXT, address)
    stage.point(hit ? at : null)
  }

  return (
    <Cell
      id="timeline"
      title={title}
      size="fill"
      body="list"
      actions={
        <>
          <Switch label="Waiting time" checked={withQueue} onChange={onQueue} />
          <ZoomTools zooming={stage.zooming} zoom={stage.zoom} fit={stage.fit} />
          {actions}
        </>
      }
      meta={headline ? <ClipText tabbable={false}>{headline}</ClipText> : undefined}
      menu={{
        data: rows.map((r) => ({
          job: r.job.name,
          kind: r.kind,
          queue_s: r.queue_s,
          start_s: r.runFrom,
          end_s: r.runTo,
        })),
      }}
    >
      {count === 0 ? (
        view.run.status === 'completed' ? (
          <Empty title="No jobs">This run ended before a job started.</Empty>
        ) : (
          <Empty title="No jobs yet">GitHub reports the jobs of a run a moment after it starts.</Empty>
        )
      ) : (
        <div className="tl-frame" data-hits={cacheHits}>
          <PieceTips pieceOf={pieceOf}>
            {(tips) => (
              <div
                className="tl-stage"
                data-side={side}
                style={{ ['--tl-side' as string]: `${side}px` }}
                ref={stage.attach}
                onClick={press}
                onKeyDown={(e) => moveOn(e, entries, (key) => flushSync(() => setRemembered(key)))}
                onFocus={(e) => land(e, tips)}
                onBlur={tips.blur}
                onPointerOver={(e) => {
                  if (!isLow(rowUnder(e.target))) tips.onPointerOver(e)
                }}
                onPointerMove={(e) => aim(e, tips)}
                onPointerLeave={tips.onPointerLeave}
                onPointerDown={(e) => {
                  tips.onPointerDown(e)
                  if (e.pointerType === 'touch') nameThing(e)
                }}
                onContextMenu={nameThing}
              >
                <div className="tl-ruler" data-ruler aria-hidden>
                  <div className="tl-plot" data-plot>
                    <svg className="tl-ticks" data-ticks>
                      <path className="tl-notches" data-notches />
                    </svg>
                    <i className="tl-sight" data-sight />
                  </div>
                </div>
                <div className="tl-rows">
                  <TimeRows stage={stage} entries={entries} always={[tabStop, pickedRow]}>
                    {(entry, at) => (
                      <TimeName
                        key={entry.key}
                        entry={entry}
                        at={at}
                        of={isWhole(entries.length) ? undefined : entries.length}
                        view={view}
                        caches={counts.get(entry.key) ?? NO_CACHES}
                        picked={entry.key === pickedRow}
                        wall={wall}
                        why={whyOf(entry)}
                        stop={tabStop === entry.key}
                      />
                    )}
                  </TimeRows>
                  <TimePlot live={rows.some((r) => r.job.status === 'in_progress')} />
                </div>
              </div>
            )}
          </PieceTips>
          {ready ? (
            <Moving view={view}>{(d) => <Drawing stage={stage} sceneAt={sceneAt} drift={d} />}</Moving>
          ) : null}
          <footer className="pane-foot" data-foot>
            {ready ? <Legend marks={marks} hits={hits} /> : null}
          </footer>
        </div>
      )}
    </Cell>
  )
}
