import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useHash } from '../../app/route'
import type { Finding, JobView, RunView } from '../../model/types'
import { Button, Skeleton, StatusIcon } from '../../ui'
import { jobs as jobsOf } from '../run/derive'
import { Block, FoldBlock, stateOf, type NodeState } from './Block'
import type { Crumb } from './Breadcrumb'
import { criticalOf } from './critical'
import { focusOf, groupsOf, writeFocus, writeGroups } from './focus'
import { Glyph } from './glyphs'
import { useGraphQuery } from './graphApi'
import { Hud } from './Hud'
import { createHover, HoverTip, type Info } from './HoverTip'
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
import { foldsWith, NO_PATH, stepId, subOf, type ChainItem, type Path } from './subflow'
import { stepLabel } from '../../model/read'
import { emptyGraph, type PipelineGraph, type Rect, type SubDir } from './types'
import { useFullscreen } from './useFullscreen'
import { usePersisted } from './usePersisted'
import { useStable } from './useStable'
import { useNarrow, useViewport } from './useViewport'
import { centerOn, frameRect, isVisible, union } from './viewport'
import './canvas.css'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

const PANEL_MIN = 280
const PANEL_MAX = 640
const PANEL_DEFAULT = 384
const DIR_KEY = 'mitoshi-canvas-flow'
const DIRS: readonly SubDir[] = ['right', 'down']
const NO_FOLDS: ReadonlySet<number> = new Set()
const NO_FINDINGS: Finding[] = []
const DENSE = 80

type PaneState = { key: string; tab: PanelTab }

const arrows: Record<string, Direction> = {
  ArrowLeft: 'left',
  ArrowRight: 'right',
  ArrowUp: 'up',
  ArrowDown: 'down',
}

const worstFirst = (
  nodes: PipelineGraph['nodes'],
  jobs: ReadonlyMap<number, JobView>,
  drift: number,
): PipelineGraph['nodes'][number] | undefined => {
  const rank = (n: PipelineGraph['nodes'][number]): number => {
    const state = stateOf(statsOf([n], jobs, [], drift))
    return state === 'failed' ? 0 : state === 'running' ? 1 : 2
  }
  return nodes.toSorted((a, b) => rank(a) - rank(b))[0]
}

const edgeClass = (
  from: NodeState,
  to: NodeState,
  linked: boolean,
  sub: boolean,
  tie: boolean,
  critical: boolean,
): string => {
  const cls = ['cv-edge']
  if (sub) cls.push('is-sub')
  if (tie) cls.push('is-tie')
  else if (to === 'running' && from !== 'queued') cls.push('is-active')
  else if (from === 'failed') cls.push('is-failed')
  else if (to === 'queued') cls.push('is-queued')
  if (critical) cls.push('is-critical')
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
      <i className="cv-key is-crit" />
      critical path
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

const selectLocal = (item: string, mode: 'push' | 'replace' = 'push'): void => {
  writeFocus({ node: item }, mode)
}

export const CanvasView = ({ view, drift, corner }: { view: RunView; drift: number; corner?: ReactNode }) => {
  const { repo, id, attempt } = view.run
  const { data: graph = emptyGraph, isError, isLoading } = useGraphQuery({ repo, id, attempt, rev: view.rev })
  const hash = useHash()
  const focus = focusOf(hash)
  const groupState = groupsOf(hash)
  const openKey = groupState.open.join('\n')
  const expanded: ReadonlySet<string> = useMemo(() => new Set(openKey ? openKey.split('\n') : []), [openKey])
  const local = focus.node ?? null
  const [open, setOpen] = useState<string | null>(null)
  const [folds, setFolds] = useState<ReadonlySet<number>>(NO_FOLDS)
  const [cursor, setCursor] = useState<string | null>(null)
  const [panelW, setPanelW] = useState(PANEL_DEFAULT)
  const [pane, setPane] = useState<PaneState>({ key: '', tab: 'overview' })
  const [profileTab, setProfileTab] = useState<ProfileTab>('tasks')
  const [flow, setFlow] = usePersisted<SubDir>(DIR_KEY, 'right', DIRS)
  const [hover] = useState(createHover)
  const stage = useRef<HTMLDivElement>(null)
  const narrow = useNarrow()
  const ready = graph.nodes.length > 0
  const full = useFullscreen(ready && !narrow, stage)

  const nodeMap = useMemo(() => new Map(graph.nodes.map((n) => [n.id, n])), [graph])
  const jobMap = useMemo(() => new Map<number, JobView>(jobsOf(view).map((j) => [j.id, j])), [view])
  const focusNode = useMemo(
    () =>
      focus.job === undefined ? undefined : graph.nodes.find((n) => n.job_ids.includes(focus.job ?? -1)),
    [graph, focus.job],
  )
  const stepNo = focusNode && focus.step !== undefined ? focus.step : null
  const sel = focusNode?.id ?? local
  const pathJob = stepNo !== null && focusNode ? focusNode.id : open
  const stepSel = stepNo !== null && pathJob !== null

  const sub = useMemo(
    () => subOf(graph, view, { job: pathJob, step: stepNo }, folds, flow),
    [graph, view, pathJob, stepNo, folds, flow],
  )
  const layout: Layout = useMemo(
    () => buildLayout({ nodes: layoutNodes(graph), edges: graph.edges, expanded, sub: sub.input, flow }),
    [graph, expanded, sub, flow],
  )
  const vp = useViewport(layout)
  const { store } = vp

  const allFindings = view.analysis.findings ?? NO_FINDINGS
  const wallRaw = Math.max(view.analysis.totals.wall_s, view.elapsed_s)
  const wall = wallRaw > 0 ? wallRaw : null

  const derived = useMemo(() => {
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
    const ownerStats = sub.node ? stats.get(sub.node.id) : undefined
    for (const c of sub.chain) {
      if (c.kind !== 'step') continue
      const st = statsOfStep(c.step, drift, ownerStats?.duration_s ?? null, c.findings)
      stats.set(c.id, st)
      infos.set(c.id, { kind: 'step', title: stepLabel(c.step.name).text, full: c.step.name, stats: st })
    }
    const states = new Map<string, NodeState>()
    for (const [k, s] of stats) states.set(k, stateOf(s))
    for (const c of sub.chain) if (c.kind === 'fold') states.set(c.id, 'done')
    return { stats, infos, itemFindings, states, ownerStats }
  }, [layout.items, nodeMap, jobMap, allFindings, drift, wall, sub])
  const { stats, infos, itemFindings, states, ownerStats } = derived

  const critical = useMemo(
    () => criticalOf(layout.items, layout.edges, nodeMap, jobMap, view.analysis.totals.critical_path),
    [layout.items, layout.edges, nodeMap, jobMap, view.analysis.totals.critical_path],
  )
  const chainById = useMemo(() => new Map<string, ChainItem>(sub.chain.map((c) => [c.id, c])), [sub.chain])
  const boxes = useMemo<Box[]>(() => [...layout.items, ...layout.steps], [layout])
  const boxMap = useMemo(() => new Map(boxes.map((b) => [b.id, b])), [boxes])

  const selItem = layout.items.find((i) => i.id === sel || (sel !== null && i.members.includes(sel)))
  const known = (cid: string | null): cid is string => cid !== null && boxMap.has(cid)
  const focusId = known(cursor) ? cursor : (selItem?.id ?? layout.items[0]?.id)
  const path: Path = pathJob === null ? NO_PATH : { job: pathJob, step: stepNo }

  const jobOf = (node: string): number | undefined => nodeMap.get(node)?.job_ids[0]

  const pushFocus = (node: string | null, step: number | null, mode: 'push' | 'replace' = 'push') => {
    const job = node === null ? undefined : jobOf(node)
    if (node !== null && job === undefined) {
      writeFocus({ node }, mode)
      return
    }
    writeFocus(job === undefined ? {} : step === null ? { job } : { job, step }, mode)
  }

  const focusNodeEl = (itemId: string) =>
    vp.el?.querySelector<HTMLElement>(`[data-cv-node="${CSS.escape(itemId)}"] .cv-hit`)?.focus()

  const reveal = (b: Box) => {
    const t = store.current()
    const s = store.size()
    if (!isVisible(t, s, b)) vp.apply((cur) => centerOn(cur, s, b.x + b.w / 2, b.y + b.h / 2))
  }

  const nextLayout = (p: Path, f: ReadonlySet<number>): Layout =>
    buildLayout({
      nodes: layoutNodes(graph),
      edges: graph.edges,
      expanded,
      sub: subOf(graph, view, p, f, flow).input,
      flow,
    })

  const frameTo = (l: Layout, node: string, step: number | null, force: boolean) => {
    if (narrow) return
    const rect = rectOf(l, node, step)
    if (!rect) return
    const t = store.current()
    const s = store.size()
    if (force || !isVisible(t, s, rect)) vp.apply(() => frameRect(s, rect))
  }

  const toggle = (group: string, on: boolean) =>
    writeGroups({
      open: on
        ? [...groupState.open.filter((g) => g !== group), group]
        : groupState.open.filter((g) => g !== group),
      shut: groupState.shut,
    })

  const selectJob = (node: string) => {
    setCursor(node)
    pushFocus(node, null)
  }

  const clickJob = (node: string) => {
    if (path.job !== node) {
      const p: Path = { job: node, step: null }
      setOpen(node)
      setFolds(NO_FOLDS)
      setCursor(node)
      pushFocus(node, null)
      frameTo(nextLayout(p, NO_FOLDS), node, null, true)
      return
    }
    if (sel === node && path.step === null) {
      setOpen(null)
      setFolds(NO_FOLDS)
      setCursor(node)
      frameTo(nextLayout(NO_PATH, NO_FOLDS), node, null, false)
      return
    }
    setOpen(node)
    selectJob(node)
  }

  const pickStep = (node: string, n: number, toggleOff: boolean) => {
    setCursor(stepId(node, n))
    if (toggleOff && path.job === node && path.step === n) {
      setOpen(node)
      pushFocus(node, null)
      return
    }
    const base = path.job === node ? folds : NO_FOLDS
    const probe = subOf(graph, view, { job: node, step: n }, base, flow)
    const f = foldsWith(probe.chain, n, base)
    const p: Path = { job: node, step: n }
    setOpen(node)
    setFolds(f)
    pushFocus(node, n)
    frameTo(nextLayout(p, f), node, n, path.job !== node)
  }

  const activate = (it: { kind: 'node' | 'group'; id: string; members: string[]; group?: string }) => {
    if (it.kind === 'group' && it.group) {
      const members = it.members.flatMap((m) => {
        const n = nodeMap.get(m)
        return n ? [n] : []
      })
      toggle(it.group, true)
      setCursor(null)
      const worst = worstFirst(members, jobMap, drift)?.id ?? null
      if (worst === null) selectLocal(it.id)
      else pushFocus(worst, null)
      return
    }
    const node = it.members[0]
    if (node === undefined) return
    const job = jobMap.get(nodeMap.get(node)?.job_ids[0] ?? -1)
    if (job?.step_views?.length) clickJob(node)
    else selectJob(node)
  }

  const onActivate = useStable((blockId: string) => {
    const c = chainById.get(blockId)
    if (c && c.kind === 'step') {
      const owner = layout.steps.find((s) => s.id === blockId)?.owner
      if (owner) pickStep(owner, c.step.number, true)
      return
    }
    const it = layout.items.find((i) => i.id === blockId)
    if (it) activate(it)
  })

  const showFindings = (key: string, select: () => void) => {
    select()
    setPane({ key, tab: 'findings' })
  }

  const onFindings = useStable((blockId: string) => {
    const c = chainById.get(blockId)
    if (c && c.kind === 'step') {
      const owner = layout.steps.find((s) => s.id === blockId)?.owner
      if (owner) showFindings(blockId, () => pickStep(owner, c.step.number, false))
      return
    }
    const it = layout.items.find((i) => i.id === blockId)
    if (!it) return
    showFindings(blockId, () => {
      if (it.kind === 'group') selectLocal(it.id)
      else selectJob(it.members[0] ?? '')
    })
  })

  const onFold = useStable((blockId: string) => {
    const c = chainById.get(blockId)
    if (!c || c.kind !== 'fold') return
    setFolds(new Set([...folds, c.key]))
    setCursor(blockId)
  })

  const collapseAll = (keep: boolean) => {
    setOpen(null)
    setFolds(NO_FOLDS)
    writeFocus(keep && focus.job !== undefined ? { job: focus.job } : {}, 'push')
    vp.fit()
  }

  const collapseOne = () => {
    if (path.job !== null && path.step !== null) {
      setOpen(path.job)
      pushFocus(path.job, null)
      focusNodeEl(stepId(path.job, path.step))
    } else if (path.job !== null) {
      setOpen(null)
      setFolds(NO_FOLDS)
      setCursor(path.job)
      focusNodeEl(path.job)
    } else {
      writeFocus({}, 'push')
    }
  }

  const changeFlow = (next: SubDir) => {
    if (next === flow) return
    setFlow(next)
    if (path.job === null || narrow) return
    const l = buildLayout({
      nodes: layoutNodes(graph),
      edges: graph.edges,
      expanded,
      sub: subOf(graph, view, path, folds, next).input,
      flow: next,
    })
    frameTo(l, path.job, path.step, true)
  }

  const move = (d: Direction) => {
    const from = focusId
    if (!from) return
    const to = neighbor(boxes, from, d, flow)
    const target = to === null ? undefined : boxMap.get(to)
    if (!target) return
    const item = layout.items.find((i) => i.id === target.id)
    if (item) {
      if (item.kind === 'group') selectLocal(item.id, 'replace')
      else pushFocus(item.members[0] ?? null, null, 'replace')
    }
    setCursor(target.id)
    reveal(target)
    focusNodeEl(target.id)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return
    if (vp.onSpaceDown(e)) return
    const inControl = e.target instanceof Element && e.target.closest('[data-cv-ui]') !== null
    if (inControl && e.key !== 'Escape') return
    const d = arrows[e.key]
    if (d) move(d)
    else if (e.key === '+' || e.key === '=') vp.zoomIn()
    else if (e.key === '-') vp.zoomOut()
    else if (e.key === '0') vp.fit()
    else if (e.key === '1') vp.zoomOne()
    else if (e.key === 'Escape') {
      if (full.phase === 'off') collapseOne()
    } else return
    e.preventDefault()
  }

  const fullOn = full.phase === 'on'
  useEffect(() => {
    if (fullOn) vp.el?.focus({ preventScroll: true })
  }, [fullOn, vp.el])

  const groups = useMemo(
    () => [...new Set(graph.nodes.flatMap((n) => (n.matrix && n.matrix.total > 1 ? [n.matrix.group] : [])))],
    [graph],
  )
  const allOpen = groups.length > 0 && groups.every((g) => expanded.has(g))
  const toggleGroups = () => writeGroups({ open: allOpen ? [] : groups, shut: groupState.shut })

  if (isLoading && graph.nodes.length === 0)
    return (
      <div className="cv-wrap">
        <Skeleton lines={8} />
      </div>
    )
  if (graph.nodes.length === 0)
    return (
      <div className="cv-wrap">
        <GuidedEmpty
          title={isError ? 'The pipeline graph could not be loaded' : 'No graph for this run'}
          why="The workflow file may be missing at this commit, or the run has no jobs yet."
          action={routeAction({ name: 'run', repo, id, attempt, tab: 'jobs' }, 'Open the jobs list')}
        />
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
          onBack={() => {
            setOpen(path.job)
            pushFocus(path.job, null)
          }}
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
            pushFocus(mid, null)
          }}
        />
      )
    }
    return <IdlePanel />
  })()

  const crumbs: Crumb[] = [
    {
      id: 'workflow',
      label: view.run.workflow || 'workflow',
      onClick: () => collapseAll(false),
    },
  ]
  const trail = selNode ? selNode.id : path.job
  if (selGroup?.group) {
    crumbs.push({ id: selGroup.id, label: selGroup.group, onClick: () => selectLocal(selGroup.id) })
  } else if (trail) {
    const label = nodeMap.get(trail)?.label ?? trail
    crumbs.push({
      id: trail,
      label,
      onClick: () => {
        setCursor(trail)
        pushFocus(trail, null)
        frameTo(layout, trail, null, true)
      },
    })
    if (stepData)
      crumbs.push({
        id: stepId(trail, stepData.step.number),
        label: stepLabel(stepData.step.name).text,
        onClick: () => frameTo(layout, trail, stepData.step.number, true),
      })
  }

  const narrowSteps: StepRowData[] = (sub.job?.step_views ?? []).map((step) => ({
    number: step.number,
    title: stepLabel(step.name).text,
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
          onOpen={onFold}
          onHover={hover.set}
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
        title={stepLabel(c.step.name).text}
        stats={s}
        selected={stepSel && path.step === c.step.number}
        open={path.step === c.step.number}
        expandable={c.profile !== null}
        focusable={focusId === st.id}
        critical={false}
        parent="job"
        onActivate={onActivate}
        onFindings={onFindings}
        onHover={hover.set}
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
        title={stepLabel(c.step.name).text}
        profile={c.profile}
        tab={profileTab}
        wall={stats.get(pr.id)?.duration_s ?? c.step.duration_s}
        onTab={setProfileTab}
      />
    )
  }

  const run = view.run
  const dense = layout.items.length > DENSE

  return (
    <div className="cv-wrap">
      <div
        ref={stage}
        className={`cv-shell${full.phase === 'off' ? '' : ' is-full'}${full.phase === 'leaving' ? ' is-leaving' : ''}`}
      >
        {full.phase === 'off' ? null : (
          <header className="cv-fullbar" data-cv-ui>
            <StatusIcon status={run.status} conclusion={run.conclusion} size={18} />
            <h2 className="cv-fulltitle">{run.title || run.workflow}</h2>
            <span className="muted mono">{run.workflow}</span>
            <Button variant="secondary" onClick={full.leave}>
              <Glyph name="exit-full" />
              Exit full screen
            </Button>
          </header>
        )}
        <div className="cv-split" style={{ ['--cv-panel-w' as string]: `${panelW}px` }}>
          {narrow ? (
            <div className="cv-list">
              {groups.length || corner ? (
                <div className="cv-list-tools">
                  {groups.length ? (
                    <Button variant="ghost" onClick={toggleGroups}>
                      {allOpen ? 'Collapse matrices' : 'Expand matrices'}
                    </Button>
                  ) : null}
                  {corner ? <div className="cv-corner">{corner}</div> : null}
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
              className={`cv-viewport${dense ? ' is-dense' : ''}`}
              role="group"
              tabIndex={-1}
              aria-label="Pipeline graph. Arrow keys move between jobs and steps, Enter opens one, Escape closes the deepest level or leaves full screen, plus and minus zoom, 0 fits the graph, 1 shows 100 percent, F toggles full screen, hold Space and drag to pan."
              onKeyDown={onKeyDown}
              {...vp.handlers}
            >
              <div
                ref={vp.attachWorld}
                className="cv-world"
                style={{ inlineSize: layout.width, blockSize: layout.height }}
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
                        selectLocal(groupId(f.group))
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
                          critical.edges.has(e.id),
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
                  const job =
                    it.kind === 'node'
                      ? jobMap.get(nodeMap.get(it.members[0] ?? '')?.job_ids[0] ?? -1)
                      : undefined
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
                      critical={critical.items.has(it.id)}
                      parent="workflow"
                      onActivate={onActivate}
                      onFindings={onFindings}
                      onHover={hover.set}
                    />
                  )
                })}
                {layout.steps.map(stepBlock)}
                {layout.profiles.map(profileCard)}
              </div>

              <HoverTip hover={hover} store={store} infos={infos} boxes={boxMap} />

              <Hud
                vp={vp}
                flow={flow}
                onFlow={changeFlow}
                canCollapse={path.job !== null}
                onCollapseAll={() => collapseAll(true)}
                hasGroups={groups.length > 0}
                allOpen={allOpen}
                onToggleGroups={toggleGroups}
                crumbs={crumbs}
                phase={full.phase}
                onFull={full.toggle}
                corner={corner}
              />

              <Legend />
              <Minimap
                layout={layout}
                states={states}
                critical={critical.items}
                store={store}
                onCenter={(wx, wy, glide) => vp.apply((cur) => centerOn(cur, store.size(), wx, wy), glide)}
              />
            </div>
          )}

          {narrow ? null : <Splitter value={panelW} min={PANEL_MIN} max={PANEL_MAX} onChange={setPanelW} />}
          <aside className="cv-panel" aria-label="Selected node">
            {panel}
          </aside>
        </div>
      </div>
    </div>
  )
}
