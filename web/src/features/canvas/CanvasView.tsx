import { useMemo, useState, type KeyboardEvent } from 'react'
import { bytes, duration, pct } from '../../lib/format'
import type { Finding, JobView, RunView } from '../../model/types'
import { Button, Empty, Skeleton, statusLook } from '../../ui'
import { jobs as jobsOf } from '../run/derive'
import { Block, FoldBlock, satLabel, stateOf, type BlockKind, type NodeState } from './Block'
import { Breadcrumb, type Crumb } from './Breadcrumb'
import { Glyph } from './glyphs'
import { useGraphQuery } from './graphApi'
import {
  buildLayout,
  groupId,
  neighbor,
  type Box,
  type Direction,
  type Layout,
  type PlacedStep,
} from './layout'
import { Minimap } from './Minimap'
import { GroupPanel, IdlePanel, NodePanel, StepPanel, type PanelTab } from './Panel'
import { profileOf, type ProfileTab } from './profile'
import { ProfileCard } from './ProfileView'
import { Splitter } from './Splitter'
import { StackedList, type StepRowData } from './StackedList'
import { findingsFor, findingsForStep, statsOf, statsOfStep, type NodeStats } from './stats'
import { foldsWith, NO_PATH, stepId, stepLabel, subOf, type ChainItem, type Path } from './subflow'
import { emptyGraph, type GraphNode, type PipelineGraph, type Rect, type SubDir } from './types'
import { usePersisted } from './usePersisted'
import { useNarrow, useViewport } from './useViewport'
import { centerOn, frameRect, isVisible, union, zoomAt } from './viewport'
import './canvas.css'

const PANEL_MIN = 280
const PANEL_MAX = 640
const PANEL_DEFAULT = 384
const ZOOM_STEP = 1.2
const DIR_KEY = 'mitoshi-canvas-flow'
const DIRS: readonly SubDir[] = ['right', 'down']
const NO_FOLDS: ReadonlySet<number> = new Set()

type PaneState = { key: string; tab: PanelTab }
type Info = { kind: BlockKind; title: string; full: string; stats: NodeStats }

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

const edgeClass = (from: NodeState, to: NodeState, linked: boolean, sub: boolean, tie: boolean): string => {
  const cls = ['cv-edge']
  if (sub) cls.push('is-sub')
  if (tie) cls.push('is-tie')
  else if (to === 'running' && from !== 'queued') cls.push('is-active')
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
    <li>
      <i className="cv-key is-sub" />
      job, click for its steps
    </li>
  </ul>
)

const layoutNodes = (graph: PipelineGraph) =>
  graph.nodes.map((n) => ({ id: n.id, ...(n.matrix ? { group: n.matrix.group } : {}) }))

const rectOf = (l: Layout, node: string, step: number | null): Rect | null => {
  const it = l.items.find((i) => i.id === node)
  if (!it) return null
  if (step === null) return it.bounds
  const sid = stepId(node, step)
  const st = l.steps.find((x) => x.id === sid)
  if (!st) return it.bounds
  const pr = l.profiles.find((x) => x.id === sid)
  return pr ? union(st, pr) : st
}

export const CanvasView = ({ view, drift }: { view: RunView; drift: number }) => {
  const { repo, id, attempt } = view.run
  const { data: graph = emptyGraph, isError, isLoading } = useGraphQuery({ repo, id, attempt, rev: view.rev })
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set())
  const [path, setPath] = useState<Path>(NO_PATH)
  const [folds, setFolds] = useState<ReadonlySet<number>>(NO_FOLDS)
  const [sel, setSel] = useState<string | null>(null)
  const [cursor, setCursor] = useState<string | null>(null)
  const [hover, setHover] = useState<string | null>(null)
  const [panelW, setPanelW] = useState(PANEL_DEFAULT)
  const [pane, setPane] = useState<PaneState>({ key: '', tab: 'overview' })
  const [profileTab, setProfileTab] = useState<ProfileTab>('tasks')
  const [dir, setDir] = usePersisted<SubDir>(DIR_KEY, 'right', DIRS)
  const narrow = useNarrow()

  const sub = useMemo(() => subOf(graph, view, path, folds, dir), [graph, view, path, folds, dir])
  const layout: Layout = useMemo(
    () => buildLayout({ nodes: layoutNodes(graph), edges: graph.edges, expanded, sub: sub.input }),
    [graph, expanded, sub],
  )
  const vp = useViewport(layout)
  const { t, size } = vp

  const jobMap = new Map<number, JobView>(jobsOf(view).map((j) => [j.id, j]))
  const nodeMap = new Map(graph.nodes.map((n) => [n.id, n]))
  const allFindings = view.analysis.findings ?? []
  const wallRaw = Math.max(view.analysis.totals.wall_s, view.elapsed_s)
  const wall = wallRaw > 0 ? wallRaw : null

  const stats = new Map<string, NodeStats>()
  const infos = new Map<string, Info>()
  const itemFindings = new Map<string, Finding[]>()
  for (const it of layout.items) {
    const members = it.members.flatMap((m) => {
      const n = nodeMap.get(m)
      return n ? [n] : []
    })
    const fs = findingsFor(allFindings, members, jobMap, it.kind === 'group' ? it.group : undefined)
    const st = statsOf(members, jobMap, fs, drift, wall)
    const title = it.kind === 'group' ? (it.group ?? it.id) : (members[0]?.label ?? it.id)
    itemFindings.set(it.id, fs)
    stats.set(it.id, st)
    infos.set(it.id, { kind: it.kind === 'group' ? 'group' : 'job', title, full: title, stats: st })
  }
  const chainById = new Map<string, ChainItem>(sub.chain.map((c) => [c.id, c]))
  const ownerStats = sub.node ? stats.get(sub.node.id) : undefined
  for (const c of sub.chain) {
    if (c.kind !== 'step') continue
    const st = statsOfStep(c.step, drift, ownerStats?.duration_s ?? null, c.findings)
    stats.set(c.id, st)
    infos.set(c.id, { kind: 'step', title: stepLabel(c.step.name), full: c.step.name, stats: st })
  }
  const states = new Map<string, NodeState>()
  for (const [k, s] of stats) states.set(k, stateOf(s))
  for (const c of sub.chain) if (c.kind === 'fold') states.set(c.id, 'done')

  const boxes: Box[] = [...layout.items, ...layout.steps]
  const selItem = layout.items.find((i) => i.id === sel || (sel !== null && i.members.includes(sel)))
  const stepSel = path.job !== null && path.step !== null && sel === path.job
  const known = (cid: string | null): cid is string => cid !== null && boxes.some((b) => b.id === cid)
  const focusId = known(cursor) ? cursor : (selItem?.id ?? layout.items[0]?.id)

  const focusNode = (itemId: string) =>
    vp.el?.querySelector<HTMLElement>(`[data-cv-node="${CSS.escape(itemId)}"] .cv-hit`)?.focus()

  const reveal = (b: Box) => {
    if (!isVisible(t, size, b)) vp.update((cur) => centerOn(cur, size, b.x + b.w / 2, b.y + b.h / 2))
  }

  const nextLayout = (p: Path, f: ReadonlySet<number>): Layout =>
    buildLayout({
      nodes: layoutNodes(graph),
      edges: graph.edges,
      expanded,
      sub: subOf(graph, view, p, f, dir).input,
    })

  const frameTo = (l: Layout, node: string, step: number | null, force: boolean) => {
    if (narrow) return
    const rect = rectOf(l, node, step)
    if (!rect) return
    if (force || !isVisible(t, size, rect)) vp.update(() => frameRect(size, rect))
  }

  const toggle = (group: string, open: boolean) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      if (open) next.add(group)
      else next.delete(group)
      return next
    })

  const selectJob = (node: string) => {
    setSel(node)
    setCursor(node)
    setPath((p) => (p.job === node ? { job: node, step: null } : p))
  }

  const clickJob = (node: string) => {
    if (path.job !== node) {
      const p: Path = { job: node, step: null }
      setPath(p)
      setFolds(NO_FOLDS)
      setSel(node)
      setCursor(node)
      frameTo(nextLayout(p, NO_FOLDS), node, null, true)
      return
    }
    if (sel === node && path.step === null) {
      setPath(NO_PATH)
      setFolds(NO_FOLDS)
      setCursor(node)
      frameTo(nextLayout(NO_PATH, NO_FOLDS), node, null, false)
      return
    }
    selectJob(node)
  }

  const pickStep = (node: string, n: number, toggleOff: boolean) => {
    setCursor(stepId(node, n))
    if (toggleOff && path.job === node && path.step === n) {
      setPath({ job: node, step: null })
      return
    }
    const base = path.job === node ? folds : NO_FOLDS
    const probe = subOf(graph, view, { job: node, step: n }, base, dir)
    const f = foldsWith(probe.chain, n, base)
    const p: Path = { job: node, step: n }
    setPath(p)
    setFolds(f)
    setSel(node)
    frameTo(nextLayout(p, f), node, n, path.job !== node)
  }

  const activate = (it: Box & { kind: 'node' | 'group'; members: string[]; group?: string }) => {
    if (it.kind === 'group' && it.group) {
      const members = it.members.flatMap((m) => {
        const n = nodeMap.get(m)
        return n ? [n] : []
      })
      toggle(it.group, true)
      setSel(worstFirst(members, jobMap, drift)?.id ?? null)
      setCursor(null)
      return
    }
    const node = it.members[0]
    if (node === undefined) return
    const job = jobMap.get(nodeMap.get(node)?.job_ids[0] ?? -1)
    if (job?.step_views?.length) clickJob(node)
    else selectJob(node)
  }

  const showFindings = (key: string, select: () => void) => {
    select()
    setPane({ key, tab: 'findings' })
  }

  const collapseAll = () => {
    setPath(NO_PATH)
    setFolds(NO_FOLDS)
    vp.fit()
  }

  const collapseOne = () => {
    if (path.job !== null && path.step !== null) {
      setPath({ job: path.job, step: null })
      focusNode(stepId(path.job, path.step))
    } else if (path.job !== null) {
      setPath(NO_PATH)
      setFolds(NO_FOLDS)
      setCursor(path.job)
      focusNode(path.job)
    } else setSel(null)
  }

  const changeDir = (next: SubDir) => {
    if (next === dir) return
    setDir(next)
    if (path.job === null || narrow) return
    const l = buildLayout({
      nodes: layoutNodes(graph),
      edges: graph.edges,
      expanded,
      sub: subOf(graph, view, path, folds, next).input,
    })
    frameTo(l, path.job, path.step, true)
  }

  const move = (d: Direction) => {
    const from = focusId
    if (!from) return
    const to = neighbor(boxes, from, d)
    const target = boxes.find((b) => b.id === to)
    if (!target) return
    const item = layout.items.find((i) => i.id === target.id)
    if (item) setSel(item.kind === 'group' ? item.id : (item.members[0] ?? null))
    setCursor(target.id)
    reveal(target)
    focusNode(target.id)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return
    const inControl = e.target instanceof Element && e.target.closest('[data-cv-ui]') !== null
    if (inControl && e.key !== 'Escape') return
    const d = arrows[e.key]
    if (d) move(d)
    else if (e.key === '+' || e.key === '=')
      vp.update((cur) => zoomAt(cur, ZOOM_STEP, size.w / 2, size.h / 2))
    else if (e.key === '-') vp.update((cur) => zoomAt(cur, 1 / ZOOM_STEP, size.w / 2, size.h / 2))
    else if (e.key === 'f') vp.fit()
    else if (e.key === 'Escape') collapseOne()
    else return
    e.preventDefault()
  }

  const groups = [
    ...new Set(graph.nodes.flatMap((n) => (n.matrix && n.matrix.total > 1 ? [n.matrix.group] : []))),
  ]
  const allOpen = groups.length > 0 && groups.every((g) => expanded.has(g))

  const hovered = hover ? infos.get(hover) : undefined
  const hoverBox = hover ? boxes.find((b) => b.id === hover) : undefined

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
  const stepData = (() => {
    const job = sub.job
    const step = job?.step_views?.find((x) => x.number === path.step)
    if (!stepSel || !job || !step) return null
    const fs = findingsForStep(allFindings, job, step)
    return {
      job,
      step,
      findings: fs,
      profile: profileOf(step),
      stats: statsOfStep(step, drift, ownerStats?.duration_s ?? null, fs),
    }
  })()
  const panelKey = stepData && path.job ? stepId(path.job, stepData.step.number) : (sel ?? '')
  const tab: PanelTab = pane.key === panelKey ? pane.tab : 'overview'
  const setTab = (next: PanelTab) => setPane({ key: panelKey, tab: next })

  const panel = (() => {
    if (stepData)
      return (
        <StepPanel
          jobName={stepData.job.name}
          step={stepData.step}
          stats={stepData.stats}
          findings={stepData.findings}
          profile={stepData.profile}
          tab={tab}
          onTab={setTab}
          profileTab={profileTab}
          onProfileTab={setProfileTab}
          onBack={() => setPath({ job: path.job, step: null })}
        />
      )
    if (selNode) {
      const fs = findingsFor(allFindings, [selNode], jobMap)
      return (
        <NodePanel
          view={view}
          node={selNode}
          job={jobMap.get(selNode.job_ids[0] ?? -1) ?? null}
          stats={statsOf([selNode], jobMap, fs, drift, wall)}
          findings={fs}
          drift={drift}
          tab={tab}
          onTab={setTab}
          onStep={(n) => pickStep(selNode.id, n, false)}
        />
      )
    }
    if (selGroup?.group) {
      const members = selGroup.members.flatMap((m) => {
        const n = nodeMap.get(m)
        return n
          ? [{ node: n, stats: statsOf([n], jobMap, findingsFor(allFindings, [n], jobMap), drift, wall) }]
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

  const look = hovered ? statusLook(hovered.stats.status, hovered.stats.conclusion) : null

  const crumbs: Crumb[] = [
    {
      id: 'workflow',
      label: view.run.workflow || 'workflow',
      onClick: () => {
        setSel(null)
        collapseAll()
      },
    },
  ]
  const trail = selNode ? selNode.id : path.job
  if (selGroup?.group) {
    const g = selGroup.group
    crumbs.push({ id: selGroup.id, label: g, onClick: () => setSel(selGroup.id) })
  } else if (trail) {
    const label = nodeMap.get(trail)?.label ?? trail
    crumbs.push({
      id: trail,
      label,
      onClick: () => {
        setSel(trail)
        setPath((p) => (p.job === trail ? { job: trail, step: null } : p))
        setCursor(trail)
        frameTo(layout, trail, null, true)
      },
    })
    if (stepData)
      crumbs.push({
        id: stepId(trail, stepData.step.number),
        label: stepLabel(stepData.step.name),
        onClick: () => frameTo(layout, trail, stepData.step.number, true),
      })
  }

  const narrowSteps: StepRowData[] = (sub.job?.step_views ?? []).map((step) => ({
    number: step.number,
    title: stepLabel(step.name),
    stats: statsOfStep(
      step,
      drift,
      ownerStats?.duration_s ?? null,
      sub.job ? findingsForStep(allFindings, sub.job, step) : [],
    ),
  }))

  const stepBlock = (st: PlacedStep) => {
    const c = chainById.get(st.id)
    if (!c) return null
    if (c.kind === 'fold')
      return (
        <FoldBlock
          key={st.id}
          id={st.id}
          rect={st}
          count={c.steps.length}
          total={c.steps.reduce((n, x) => n + x.duration_s, 0)}
          focusable={focusId === st.id}
          selected={false}
          onOpen={() => {
            setFolds(new Set([...folds, c.key]))
            setCursor(st.id)
          }}
          onHover={setHover}
        />
      )
    const s = stats.get(st.id)
    if (!s) return null
    return (
      <Block
        key={st.id}
        kind="step"
        id={st.id}
        rect={st}
        title={stepLabel(c.step.name)}
        stats={s}
        selected={stepSel && path.step === c.step.number}
        open={path.step === c.step.number}
        expandable={c.profile !== null}
        focusable={focusId === st.id}
        parent="job"
        onActivate={() => pickStep(st.owner, c.step.number, true)}
        onFindings={() => showFindings(st.id, () => pickStep(st.owner, c.step.number, false))}
        onHover={setHover}
      />
    )
  }

  const profileCard = (pr: Rect & { id: string }) => {
    const c = chainById.get(pr.id)
    if (!c || c.kind !== 'step' || !c.profile) return null
    return (
      <ProfileCard
        key={`profile:${pr.id}`}
        rect={pr}
        title={stepLabel(c.step.name)}
        profile={c.profile}
        tab={profileTab}
        wall={stats.get(pr.id)?.duration_s ?? c.step.duration_s}
        onTab={setProfileTab}
      />
    )
  }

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
              titles={new Map([...infos].map(([k, v]) => [k, v.title]))}
              stats={stats}
              selected={sel}
              openId={path.job}
              steps={narrowSteps}
              selectedStep={stepSel ? path.step : null}
              onActivate={activate}
              onStep={(n) => path.job && pickStep(path.job, n, true)}
            />
          </div>
        ) : (
          <div
            ref={vp.ref}
            className={`cv-viewport${vp.dragging ? ' is-dragging' : ''}`}
            role="group"
            aria-label="Pipeline graph. Arrow keys move between jobs and steps, Enter opens one, Escape closes the deepest level, plus and minus zoom, F fits the graph."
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
              {layout.regions.map((r) => (
                <div
                  key={r.id}
                  className="cv-region"
                  aria-hidden
                  style={{ transform: `translate(${r.x}px, ${r.y}px)`, inlineSize: r.w, blockSize: r.h }}
                />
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
                        e.sub,
                        e.to.startsWith('profile:'),
                      )}
                      d={e.d}
                    />
                  )
                })}
              </svg>
              {layout.items.map((it) => {
                const s = stats.get(it.id)
                const info = infos.get(it.id)
                if (!s || !info) return null
                const node = it.members[0] ?? ''
                const job = it.kind === 'node' ? jobMap.get(nodeMap.get(node)?.job_ids[0] ?? -1) : undefined
                return (
                  <Block
                    key={it.id}
                    kind={info.kind}
                    id={it.id}
                    rect={it}
                    title={info.title}
                    stats={s}
                    selected={selItem?.id === it.id && !stepSel}
                    open={path.job === it.id}
                    expandable={Boolean(job?.step_views?.length)}
                    focusable={focusId === it.id}
                    parent="workflow"
                    onActivate={() => activate(it)}
                    onFindings={() =>
                      showFindings(it.id, () => (it.kind === 'group' ? setSel(it.id) : selectJob(node)))
                    }
                    onHover={setHover}
                  />
                )
              })}
              {layout.steps.map(stepBlock)}
              {layout.profiles.map(profileCard)}
            </div>

            {hovered && hoverBox && look && !vp.dragging ? (
              <div
                className="cv-tip"
                role="presentation"
                style={{
                  insetInlineStart: t.x + (hoverBox.x + hoverBox.w / 2) * t.k,
                  insetBlockStart: t.y + hoverBox.y * t.k,
                }}
              >
                <strong>{hovered.full}</strong>
                <span>
                  {look.label}
                  {hovered.stats.status === 'in_progress' && hovered.stats.pct !== null
                    ? ` · ${Math.round(hovered.stats.pct)}%`
                    : ''}
                </span>
                <span className="mono">
                  wall {duration(hovered.stats.duration_s)}
                  {hovered.kind === 'step' ? '' : ` · queued ${duration(hovered.stats.queue_s)}`}
                  {hovered.stats.share !== null
                    ? ` · ${Math.round(hovered.stats.share)}% of the ${hovered.kind === 'step' ? 'job' : 'workflow'}`
                    : ''}
                </span>
                {hovered.stats.sampled ? (
                  <span className="mono">
                    cpu {pct(hovered.stats.cpu_avg)} · mem {hovered.stats.mem_kind}{' '}
                    {pct(hovered.stats.mem_pct)}
                  </span>
                ) : (
                  <span className="mono">no runner samples</span>
                )}
                {hovered.stats.disk_read + hovered.stats.disk_write > 0 ? (
                  <span className="mono">
                    disk read {bytes(hovered.stats.disk_read)} · written {bytes(hovered.stats.disk_write)}
                  </span>
                ) : null}
                {hovered.stats.saturation ? (
                  <span className="mono">saturation: {satLabel[hovered.stats.saturation]}</span>
                ) : null}
                {hovered.kind === 'group' ? (
                  <span className="mono">
                    {hovered.stats.count} jobs · {hovered.stats.failed} failed · {hovered.stats.running}{' '}
                    running
                  </span>
                ) : null}
                {hovered.stats.findings > 0 ? (
                  <span>
                    {hovered.stats.findings} findings, top {hovered.stats.top_severity}
                  </span>
                ) : null}
              </div>
            ) : null}

            <div className="cv-hud" data-cv-ui>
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
                <span className="cv-tools-sep" aria-hidden />
                <Button
                  className="btn-icon"
                  aria-label="Lay steps out to the right"
                  aria-pressed={dir === 'right'}
                  onClick={() => changeDir('right')}
                >
                  <Glyph name="flow-right" />
                </Button>
                <Button
                  className="btn-icon"
                  aria-label="Lay steps out downward"
                  aria-pressed={dir === 'down'}
                  onClick={() => changeDir('down')}
                >
                  <Glyph name="flow-down" />
                </Button>
                <Button
                  className="btn-icon"
                  aria-label="Collapse all steps"
                  disabled={path.job === null}
                  onClick={collapseAll}
                >
                  <Glyph name="collapse-all" />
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
              <Breadcrumb crumbs={crumbs} />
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
