import { useMemo, useState, type KeyboardEvent } from 'react'
import { duration, pct } from '../../lib/format'
import type { Finding, JobView, RunView } from '../../model/types'
import { Button, Empty, Skeleton, statusLook } from '../../ui'
import { jobs as jobsOf } from '../run/derive'
import { Glyph } from './glyphs'
import { useGraphQuery } from './graphApi'
import { buildLayout, groupId, neighbor, type Direction, type Layout, type Placed } from './layout'
import { Minimap } from './Minimap'
import { NodeCard, stateOf, type NodeState } from './NodeCard'
import { GroupPanel, IdlePanel, NodePanel } from './Panel'
import { Splitter } from './Splitter'
import { StackedList } from './StackedList'
import { findingsFor, statsOf, type NodeStats } from './stats'
import { emptyGraph, type GraphNode } from './types'
import { useNarrow, useViewport } from './useViewport'
import { centerOn, isVisible, zoomAt } from './viewport'
import './canvas.css'

const PANEL_MIN = 280
const PANEL_MAX = 640
const PANEL_DEFAULT = 384
const ZOOM_STEP = 1.2

const arrows: Record<string, Direction> = {
  ArrowLeft: 'left',
  ArrowRight: 'right',
  ArrowUp: 'up',
  ArrowDown: 'down',
}

const worstFirst = (
  nodes: GraphNode[],
  jobs: ReadonlyMap<number, JobView>,
  drift: number,
): GraphNode | undefined => {
  const rank = (n: GraphNode): number => {
    const state = stateOf(statsOf([n], jobs, [], drift))
    return state === 'failed' ? 0 : state === 'running' ? 1 : 2
  }
  return nodes.toSorted((a, b) => rank(a) - rank(b))[0]
}

const edgeClass = (from: NodeState, to: NodeState, linked: boolean): string => {
  const cls = ['cv-edge']
  if (to === 'running' && from !== 'queued') cls.push('is-active')
  else if (from === 'failed') cls.push('is-failed')
  else if (to === 'queued') cls.push('is-queued')
  if (linked) cls.push('is-linked')
  return cls.join(' ')
}

const Legend = () => (
  <ul className="cv-legend" aria-label="Legend" data-cv-ui>
    <li>
      <i className="cv-key is-queued" />
      queued
    </li>
    <li>
      <i className="cv-key is-running" />
      running
    </li>
    <li>
      <i className="cv-key is-done" />
      done
    </li>
    <li>
      <i className="cv-key is-failed" />
      failed
    </li>
    <li>
      <i className="cv-key is-stack" />
      matrix, click to expand
    </li>
  </ul>
)

export const CanvasView = ({ view, drift }: { view: RunView; drift: number }) => {
  const { repo, id, attempt } = view.run
  const { data: graph = emptyGraph, isError, isLoading } = useGraphQuery({ repo, id, attempt, rev: view.rev })
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set())
  const [sel, setSel] = useState<string | null>(null)
  const [hover, setHover] = useState<string | null>(null)
  const [panelW, setPanelW] = useState(PANEL_DEFAULT)
  const narrow = useNarrow()

  const layout: Layout = useMemo(
    () =>
      buildLayout({
        nodes: graph.nodes.map((n) => ({ id: n.id, ...(n.matrix ? { group: n.matrix.group } : {}) })),
        edges: graph.edges,
        expanded,
      }),
    [graph, expanded],
  )
  const vp = useViewport(layout)
  const { t, size } = vp

  const jobMap = new Map<number, JobView>(jobsOf(view).map((j) => [j.id, j]))
  const nodeMap = new Map(graph.nodes.map((n) => [n.id, n]))
  const allFindings = view.analysis.findings ?? []

  const stats = new Map<string, NodeStats>()
  const titles = new Map<string, string>()
  const itemFindings = new Map<string, Finding[]>()
  for (const it of layout.items) {
    const members = it.members.flatMap((m) => {
      const n = nodeMap.get(m)
      return n ? [n] : []
    })
    const fs = findingsFor(allFindings, members, jobMap, it.kind === 'group' ? it.group : undefined)
    itemFindings.set(it.id, fs)
    stats.set(it.id, statsOf(members, jobMap, fs, drift))
    titles.set(it.id, it.kind === 'group' ? (it.group ?? it.id) : (members[0]?.label ?? it.id))
  }
  const states = new Map<string, NodeState>()
  for (const [k, s] of stats) states.set(k, stateOf(s))

  const selItem = layout.items.find((i) => i.id === sel || (sel !== null && i.members.includes(sel)))
  const focusId = selItem?.id ?? layout.items[0]?.id

  const focusNode = (itemId: string) =>
    vp.el?.querySelector<HTMLElement>(`[data-cv-node="${CSS.escape(itemId)}"]`)?.focus()

  const reveal = (it: Placed) => {
    if (!isVisible(t, size, it)) vp.update((cur) => centerOn(cur, size, it.x + it.w / 2, it.y + it.h / 2))
  }

  const toggle = (group: string, open: boolean) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      if (open) next.add(group)
      else next.delete(group)
      return next
    })

  const activate = (it: Placed) => {
    if (it.kind === 'group' && it.group) {
      const members = it.members.flatMap((m) => {
        const n = nodeMap.get(m)
        return n ? [n] : []
      })
      toggle(it.group, true)
      setSel(worstFirst(members, jobMap, drift)?.id ?? null)
      return
    }
    setSel(it.members[0] ?? null)
  }

  const move = (dir: Direction) => {
    const from = selItem?.id ?? layout.items[0]?.id
    if (!from) return
    const to = neighbor(layout.items, from, dir)
    const target = layout.items.find((i) => i.id === to)
    if (!target) return
    setSel(target.kind === 'group' ? target.id : (target.members[0] ?? null))
    reveal(target)
    focusNode(target.id)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return
    const dir = arrows[e.key]
    if (dir) move(dir)
    else if (e.key === '+' || e.key === '=')
      vp.update((cur) => zoomAt(cur, ZOOM_STEP, size.w / 2, size.h / 2))
    else if (e.key === '-') vp.update((cur) => zoomAt(cur, 1 / ZOOM_STEP, size.w / 2, size.h / 2))
    else if (e.key === 'f') vp.fit()
    else if (e.key === 'Escape') setSel(null)
    else return
    e.preventDefault()
  }

  const groups = [
    ...new Set(graph.nodes.flatMap((n) => (n.matrix && n.matrix.total > 1 ? [n.matrix.group] : []))),
  ]
  const allOpen = groups.length > 0 && groups.every((g) => expanded.has(g))

  const hovered = hover ? layout.items.find((i) => i.id === hover) : undefined
  const hoverStats = hovered ? stats.get(hovered.id) : undefined
  const hoverTitle = hovered ? titles.get(hovered.id) : undefined

  if (isLoading && graph.nodes.length === 0)
    return (
      <div className="cv-wrap">
        <Skeleton lines={8} />
      </div>
    )
  if (graph.nodes.length === 0)
    return (
      <div className="cv-wrap">
        <Empty title={isError ? 'The pipeline graph could not be loaded' : 'No graph for this run'}>
          The workflow file may be missing at this commit, or the run has no jobs yet.
        </Empty>
      </div>
    )

  const selNode = sel && !sel.startsWith('group:') ? nodeMap.get(sel) : undefined
  const selGroup = sel?.startsWith('group:') ? layout.items.find((i) => i.id === sel) : undefined

  const panel = (() => {
    if (selNode) {
      const fs = findingsFor(allFindings, [selNode], jobMap)
      return (
        <NodePanel
          view={view}
          node={selNode}
          job={jobMap.get(selNode.job_ids[0] ?? -1) ?? null}
          stats={statsOf([selNode], jobMap, fs, drift)}
          findings={fs}
          drift={drift}
        />
      )
    }
    if (selGroup?.group) {
      const members = selGroup.members.flatMap((m) => {
        const n = nodeMap.get(m)
        return n
          ? [{ node: n, stats: statsOf([n], jobMap, findingsFor(allFindings, [n], jobMap), drift) }]
          : []
      })
      return (
        <GroupPanel
          group={selGroup.group}
          stats={stats.get(selGroup.id) ?? statsOf([], jobMap, [], drift)}
          members={members}
          findings={itemFindings.get(selGroup.id) ?? []}
          onSelect={(mid) => {
            toggle(selGroup.group ?? '', true)
            setSel(mid)
          }}
        />
      )
    }
    return <IdlePanel />
  })()

  const look = hoverStats ? statusLook(hoverStats.status, hoverStats.conclusion) : null

  return (
    <div className="cv-wrap">
      <div className="cv-split" style={{ ['--cv-panel-w' as string]: `${panelW}px` }}>
        {narrow ? (
          <div className="cv-list">
            {groups.length ? (
              <div className="cv-list-tools">
                <Button variant="ghost" onClick={() => setExpanded(allOpen ? new Set() : new Set(groups))}>
                  {allOpen ? 'Collapse matrices' : 'Expand matrices'}
                </Button>
              </div>
            ) : null}
            <StackedList
              items={layout.items}
              titles={titles}
              stats={stats}
              selected={sel}
              onActivate={activate}
            />
          </div>
        ) : (
          <div
            ref={vp.ref}
            className={`cv-viewport${vp.dragging ? ' is-dragging' : ''}`}
            role="group"
            aria-label="Pipeline graph. Arrow keys move between nodes, plus and minus zoom, F fits the graph."
            onKeyDown={onKeyDown}
            {...vp.handlers}
          >
            <div
              className="cv-world"
              style={{
                inlineSize: layout.width,
                blockSize: layout.height,
                transform: `translate(${t.x}px, ${t.y}px) scale(${t.k})`,
              }}
            >
              {layout.frames.map((f) => (
                <div
                  key={f.id}
                  className="cv-frame"
                  style={{ transform: `translate(${f.x}px, ${f.y}px)`, inlineSize: f.w, blockSize: f.h }}
                >
                  <button
                    type="button"
                    className="cv-frame-head"
                    data-cv-ui
                    aria-label={`Collapse ${f.group}`}
                    onClick={() => {
                      toggle(f.group, false)
                      setSel(groupId(f.group))
                    }}
                  >
                    <Glyph name="collapse" size={14} />
                    <span>{f.group}</span>
                  </button>
                </div>
              ))}
              <svg className="cv-edges" width={layout.width} height={layout.height} aria-hidden>
                {layout.edges.map((e) => {
                  const linked = selItem !== undefined && (e.from === selItem.id || e.to === selItem.id)
                  return (
                    <path
                      key={e.id}
                      className={edgeClass(
                        states.get(e.from) ?? 'queued',
                        states.get(e.to) ?? 'queued',
                        linked,
                      )}
                      d={e.d}
                    />
                  )
                })}
              </svg>
              {layout.items.map((it) => {
                const s = stats.get(it.id)
                if (!s) return null
                return (
                  <NodeCard
                    key={it.id}
                    item={it}
                    title={titles.get(it.id) ?? it.id}
                    stats={s}
                    selected={selItem?.id === it.id}
                    focusable={focusId === it.id}
                    onActivate={() => activate(it)}
                    onHover={setHover}
                  />
                )
              })}
            </div>

            {hovered && hoverStats && look && !vp.dragging ? (
              <div
                className="cv-tip"
                role="presentation"
                style={{
                  insetInlineStart: t.x + (hovered.x + hovered.w / 2) * t.k,
                  insetBlockStart: t.y + hovered.y * t.k,
                }}
              >
                <strong>{hoverTitle}</strong>
                <span>
                  {look.label}
                  {hoverStats.status === 'in_progress' && hoverStats.pct !== null
                    ? ` · ${Math.round(hoverStats.pct)}%`
                    : ''}
                </span>
                <span className="mono">
                  wall {duration(hoverStats.duration_s)} · queued {duration(hoverStats.queue_s)}
                </span>
                <span className="mono">
                  cpu {pct(hoverStats.cpu_avg)} · mem peak {pct(hoverStats.mem_peak_pct)}
                </span>
                {hovered.kind === 'group' ? (
                  <span className="mono">
                    {hoverStats.count} jobs · {hoverStats.failed} failed · {hoverStats.running} running
                  </span>
                ) : null}
                {hoverStats.findings > 0 ? (
                  <span>
                    {hoverStats.findings} findings, top {hoverStats.top_severity}
                  </span>
                ) : null}
              </div>
            ) : null}

            <div className="cv-tools" data-cv-ui>
              <Button
                className="btn-icon"
                aria-label="Zoom out"
                onClick={() => vp.update((cur) => zoomAt(cur, 1 / ZOOM_STEP, size.w / 2, size.h / 2))}
              >
                <Glyph name="minus" />
              </Button>
              <span className="mono cv-zoom" aria-live="polite">
                {Math.round(t.k * 100)}%
              </span>
              <Button
                className="btn-icon"
                aria-label="Zoom in"
                onClick={() => vp.update((cur) => zoomAt(cur, ZOOM_STEP, size.w / 2, size.h / 2))}
              >
                <Glyph name="plus" />
              </Button>
              <Button className="btn-icon" aria-label="Fit graph to screen" onClick={vp.fit}>
                <Glyph name="fit" />
              </Button>
              {groups.length ? (
                <Button
                  className="btn-icon"
                  aria-label={allOpen ? 'Collapse all matrices' : 'Expand all matrices'}
                  aria-pressed={allOpen}
                  onClick={() => setExpanded(allOpen ? new Set() : new Set(groups))}
                >
                  <Glyph name={allOpen ? 'stack' : 'unstack'} />
                </Button>
              ) : null}
            </div>

            <Legend />
            <Minimap
              layout={layout}
              states={states}
              t={t}
              size={size}
              onCenter={(wx, wy) => vp.update((cur) => centerOn(cur, size, wx, wy))}
            />
          </div>
        )}

        {narrow ? null : <Splitter value={panelW} min={PANEL_MIN} max={PANEL_MAX} onChange={setPanelW} />}
        <aside className="cv-panel" aria-label="Selected node">
          {panel}
        </aside>
      </div>
    </div>
  )
}
