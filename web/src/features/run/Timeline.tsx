import {
  useLayoutEffect,
  useMemo,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import { useHash } from '../../app/route'
import { tickLabel } from '../../lib/chart/tickLabel'
import { useExternalStore } from '../../lib/externalStore'
import { focusedByKeyboard } from '../../lib/keyboardFocus'
import type { RunView } from '../../model/types'
import { Cell, Empty, Switch } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { createAxis } from './canvas/axis'
import { NO_GRAPH } from './canvas/graph'
import { useRunGraphQuery } from './canvas/graphApi'
import { headlineOf } from './canvas/headline'
import { marksOf } from './canvas/legend'
import { Legend } from './canvas/Legend'
import { PieceTips } from './canvas/PieceTips'
import { planOf } from './canvas/plan'
import { lightRow, rowUnder } from './canvas/rowLight'
import { ticksIn } from './canvas/sight'
import { cacheCount, stepOfPiece, stripOf, timedPieces, type CacheCount, type Piece } from './canvas/strip'
import { at, TimeLane, waitShows } from './canvas/TimeLane'
import { TimeName } from './canvas/TimeNames'
import { useRunCaches } from './canvas/useRunCaches'
import { ZoomTools } from './canvas/ZoomTools'
import { buildChart } from './chart'
import { wallOf } from './derive'
import { flipGroup, groupOpen, groupsOf, writeGroups, type Groups } from './groups'
import {
  entriesOf,
  foldedLines,
  groupKey,
  jobKey,
  rowHeight,
  rowTowards,
  stretchOf,
  tabStopOf,
  tracesOf,
} from './timeline'
import './parts.css'
import './timeline.css'

const NO_STEPS: ReadonlySet<number> = new Set()

const AT_FIRST = { groups: { open: [], shut: [] }, selected: null, steps: NO_STEPS }

const NO_CACHES: CacheCount = { hit: 0, miss: 0, first: null }

const TICK_LABEL_PX = 52

const moveOn = (e: KeyboardEvent<HTMLElement>): void => {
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
  const rows = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-tl-focus]')]
  const next = rowTowards(e.key, rows.indexOf(target), rows.length)
  if (next === undefined) return
  e.preventDefault()
  rows[next]?.focus()
}

export type TimelineProps = {
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number, step?: number) => void
  withQueue: boolean
  onQueue: (on: boolean) => void
  /** Reads what the caches did from the job logs, one request for each job the server has not read yet. */
  withCaches?: boolean
  title?: string
  actions?: ReactNode
  groups?: Groups
  onGroups?: (groups: Groups) => void
}

/** The jobs of a run on one time axis the reader zooms and drags: a matrix folds, a job opens its steps, a piece opens its log. Its open groups live in the address of the run page unless `groups` holds them. */
export const Timeline = ({
  view,
  drift,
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
  const inAddress = groupsOf(useHash())
  const groups = held ?? inAddress
  const [axis] = useState(createAxis)
  const [steps, setSteps] = useState<ReadonlySet<number>>(NO_STEPS)
  const [remembered, setRemembered] = useState<string | null>(null)
  const frame = useExternalStore(axis.frame)
  const { px } = frame
  const room = useExternalStore(axis.room)
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const count = (view.jobs ?? []).length
  const caches = useRunCaches(key, withCaches)
  const { data: graph = NO_GRAPH } = useRunGraphQuery({ ...key, jobs: count })

  const { boxes } = useMemo(() => planOf(view.jobs ?? [], graph), [view.jobs, graph])
  const chart = useMemo(() => buildChart(view, drift, withQueue), [view, drift, withQueue])
  const entries = entriesOf(chart, boxes, { groups, selected, steps })
  const traces = tracesOf(chart, entries)
  const drawn = useMemo(
    () =>
      new Map<number, readonly Piece[]>(
        [...chart.rows.values()].map((r) => [r.job.id, timedPieces(r.job, caches, drift, px)]),
      ),
    [chart, caches, drift, px],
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
  const rows = [...chart.rows.values()]
  const marks = marksOf([...drawn.values()].flat(), [
    ...(withQueue && rows.some((r) => waitShows(r, px)) ? (['wait'] as const) : []),
    ...(rows.some((r) => r.etaTo > r.runTo) ? (['left'] as const) : []),
    ...(traces.size > 0 ? (['crit'] as const) : []),
    ...(chart.now === null ? [] : (['now'] as const)),
  ])
  const ticks = ticksIn(frame.from, frame.to, px)
  const headline = headlineOf(boxes)
  const tabStop = tabStopOf(entries, remembered, selected)
  const wall = chart.now === null ? wallOf(view, drift) : 0
  const height = useMemo(
    () =>
      rowHeight(
        room,
        entriesOf(chart, boxes, AT_FIRST).map((e) =>
          e.type === 'group' && !e.open ? foldedLines(e.rows.length).height : 0,
        ),
      ),
    [room, chart, boxes],
  )
  const picked = stretchOf(entries.find((e) => e.key === (selected === null ? remembered : jobKey(selected))))

  useLayoutEffect(
    function tellTheAxisHowLongItIs() {
      axis.span(chart.span)
    },
    [axis, chart.span],
  )
  useLayoutEffect(function zoomWhereTheReaderLooks() {
    axis.aim(picked)
    axis.weigh(rows.flatMap((r) => r.steps.map((s) => s.from)))
  })

  const pieceOf = (job: number, piece: number): Piece | undefined =>
    drawn.get(job)?.find((p) => p.key === piece)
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
    if (entry?.type === 'group')
      onGroups(flipGroup(groups, entry.lane.key, groupOpen(groups, entry.lane, selected)))
  }
  const bringIn = (row: string | null) => {
    const stretch = stretchOf(entries.find((e) => e.key === row))
    if (stretch) axis.show(stretch)
  }
  const press = (e: MouseEvent<HTMLElement>) => {
    if (!(e.target instanceof Element)) return
    const el = e.target.closest<HTMLElement>('[data-fold], [data-group], [data-pick], [data-piece]')
    if (!el) return
    const { fold, group, pick, step, piece } = el.dataset
    if (fold !== undefined) flipSteps(Number(fold))
    else if (group !== undefined) flip(group)
    else if (pick !== undefined) {
      bringIn(rowUnder(el))
      onSelect(Number(pick), step === undefined ? undefined : Number(step))
    } else {
      const job = Number(el.closest<HTMLElement>('[data-job]')?.dataset.job)
      const found = pieceOf(job, Number(piece))
      const start = chart.rows.get(job)?.runFrom ?? 0
      if (found) axis.show({ from: start + found.from, to: start + found.from + found.seconds })
      onSelect(job, stepOfPiece(found))
    }
  }
  const land = (e: FocusEvent<HTMLElement>) => {
    const row = e.target.dataset['tlKey']
    if (row === undefined) return
    setRemembered(row)
    if (focusedByKeyboard(e.target)) bringIn(row)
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
          <ZoomTools percent={axis.percent} zoom={axis.zoom} fit={axis.fit} />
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
        <div className="tl-frame">
          <PieceTips pieceOf={pieceOf}>
            {(tips) => (
              <div
                className="tl-stage"
                ref={axis.attach}
                onClick={press}
                onKeyDown={moveOn}
                onFocus={land}
                onPointerOver={(e: PointerEvent<HTMLElement>) => {
                  if (e.pointerType !== 'touch') lightRow(e.currentTarget, rowUnder(e.target))
                  tips.onPointerOver(e)
                }}
                onPointerLeave={(e) => {
                  lightRow(e.currentTarget, null)
                  tips.onPointerLeave()
                }}
                onPointerDown={tips.onPointerDown}
              >
                <div className="tl-axis" aria-hidden>
                  <div className="tl-plot" data-plot>
                    <div className="tl-ticks">
                      <div className="tl-moved" data-moved>
                        {ticks.map((t) => (
                          <span key={t} className="tl-tick mono" style={at(t)}>
                            {(chart.span - t) * px < TICK_LABEL_PX && t > 0 ? null : (
                              <span>{tickLabel(t)}</span>
                            )}
                          </span>
                        ))}
                      </div>
                    </div>
                    <i className="tl-sight" data-sight />
                  </div>
                </div>
                <div className="tl-rows" style={{ ['--tl-row' as string]: `${height}px` }}>
                  <ul className="tl-names" data-names aria-label="Jobs on a shared time axis">
                    {entries.map((entry) => (
                      <TimeName
                        key={entry.key}
                        entry={entry}
                        caches={counts.get(entry.key) ?? NO_CACHES}
                        picked={entry.type === 'job' && entry.job.id === selected}
                        drift={drift}
                        wall={wall}
                        stop={tabStop === entry.key}
                      />
                    ))}
                  </ul>
                  <div className="tl-plot is-lanes" aria-hidden>
                    <div className="tl-moved" data-moved>
                      <div className="tl-grid">
                        {ticks.map((t) => (
                          <i key={t} className="tl-rule" style={at(t)} />
                        ))}
                        {chart.now === null ? null : <i className="tl-now" style={at(chart.now)} />}
                      </div>
                      {entries.map((entry) => (
                        <TimeLane
                          key={entry.key}
                          entry={entry}
                          drawn={drawn}
                          step={
                            entry.type === 'step'
                              ? stripOf(entry.job, caches, drift, 0).pieces.find(
                                  (p) => p.key === entry.bar.number,
                                )
                              : undefined
                          }
                          trace={traces.get(entry.key)}
                          waits={withQueue}
                          px={px}
                        />
                      ))}
                    </div>
                  </div>
                </div>
              </div>
            )}
          </PieceTips>
          <footer className="pane-foot">
            <Legend marks={marks} />
          </footer>
        </div>
      )}
    </Cell>
  )
}
