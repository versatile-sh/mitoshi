import { safeHref } from '../../lib/safeHref'
import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import { readFramework, readReport } from '../e2e/read'
import type { Shards } from '../e2e/types'
import {
  changeStates,
  severities,
  type AccessChange,
  type AccessProblem,
  type AccessRule,
  type Box,
  type ChangeState,
  type ControlRow,
  type Count,
  type FleetInterface,
  type FleetPoint,
  type FleetRepo,
  type FleetRule,
  type FleetView,
  type InterfaceChange,
  type MapControl,
  type PixelSize,
  type PullInterface,
  type RunAccess,
  type RunInterface,
  type RunSurface,
  type Severity,
  type SeverityCount,
  type SurfaceBase,
  type SurfaceFacts,
  type SurfaceTest,
  type ViewMap,
  type ViewRow,
} from './types'

const known = <T extends string>(all: readonly T[], v: unknown): T | null => all.find((x) => x === v) ?? null

const state = (v: unknown): ChangeState | null => known(changeStates, v)

const severity = (v: unknown): Severity | null => known(severities, v)

const nums = (v: unknown): number[] =>
  Array.isArray(v) ? v.filter((x): x is number => typeof x === 'number' && Number.isFinite(x)) : []

const orNull = <T>(v: unknown, read: (o: Json) => T): T | null =>
  v === null || v === undefined ? null : read(asRecord(v))

const count = (o: Json): Count => ({ controls: num(o['controls']), used: num(o['used']) })

const base = (o: Json): SurfaceBase => ({
  run_id: num(o['run_id']),
  run_attempt: num(o['run_attempt']),
  run_number: num(o['run_number']),
  sha: str(o['sha']),
  at: str(o['at']),
  partial: o['partial'] === true,
  total: orNull(o['total'], count),
  problems: numOrNull(o['problems']),
})

const facts = (o: Json): SurfaceFacts => ({
  base: orNull(o['base'], base),
  no_base: str(o['no_base']),
  gaps: texts(o['gaps']),
  notes: readReport({ coverage: o['notes'] }).coverage,
  sources: texts(o['sources']),
})

const control = (o: Json): ControlRow => ({
  id: str(o['id']),
  view: str(o['view']),
  views: num(o['views']),
  on: str(o['on']),
  role: str(o['role']),
  name: str(o['name']),
  to: str(o['to']),
  test_id: str(o['test_id']),
  selector: str(o['selector']),
  in: str(o['in']),
  count: num(o['count']),
  off: o['off'] === true,
  tests: num(o['tests']),
  state: state(o['state']),
  lost: o['lost'] === true,
})

const viewRow = (o: Json): ViewRow => ({
  ...count(o),
  view: str(o['view']),
  tests: num(o['tests']),
  state: state(o['state']),
  fresh: numOrNull(o['new']),
  untested: numOrNull(o['untested']),
  problems: numOrNull(o['problems']),
})

const change = (o: Json): InterfaceChange => ({
  fresh: num(o['new']),
  untested: num(o['untested']),
  lost: num(o['lost']),
})

const shards = (o: Json): Shards => ({
  total: num(o['total']),
  reported: nums(o['reported']),
  missing: nums(o['missing']),
})

/** Reads which controls the tests of a run used; anything malformed is dropped and what nobody can know stays null. */
export const readRunInterface = (body: unknown): RunInterface => {
  const o = asRecord(body)
  return {
    ...facts(o),
    tools: texts(o['tools']),
    tests: num(o['tests']),
    total: orNull(o['total'], count),
    shared: count(asRecord(o['shared'])),
    views: list(o['views']).map(viewRow),
    controls: list(o['controls']).map(control),
    unopened: list(o['unopened']).map((u) => ({ view: str(u['view']), from: texts(u['from']) })),
    shards: orNull(o['shards'], shards),
    change: orNull(o['change'], change),
  }
}

const problem = (o: Json): AccessProblem => ({
  id: str(o['id']),
  rule: str(o['rule']),
  tool: str(o['tool']),
  severity: severity(o['severity']),
  role: str(o['role']),
  name: str(o['name']),
  selector: str(o['selector']),
  message: str(o['message']),
  count: num(o['count']),
  review: o['review'] === true,
  tests: num(o['tests']),
  state: state(o['state']),
  places: list(o['places']).map((p) => ({
    view: str(p['view']),
    control: str(p['control']),
    state: state(p['state']),
  })),
})

const box = (v: unknown): Box | null => {
  const [x, y, w, h] = nums(v)
  return x !== undefined && y !== undefined && w !== undefined && h !== undefined && w >= 0 && h >= 0
    ? [x, y, w, h]
    : null
}

const size = (v: unknown): PixelSize => {
  const [w = 0, h = 0] = nums(v)
  return [Math.max(0, w), Math.max(0, h)]
}

const mapControl = (o: Json, problems: readonly AccessProblem[]): MapControl => {
  const about = nums(o['problems']).filter((i) => problems[i])
  return {
    ...control(o),
    shared: o['shared'] === true,
    places: list(o['places']).flatMap((p) => {
      const at = box(p['box'])
      return at ? [{ screen: num(p['screen']), box: at, look: p['look'] === true }] : []
    }),
    used_by: nums(o['used_by']),
    problems: about.filter((i) => !problems[i]?.review),
    doubts: about.filter((i) => problems[i]?.review),
  }
}

const test = (o: Json): SurfaceTest => ({
  id: str(o['id']),
  tool: readFramework(o['tool']),
  spec: str(o['spec']),
  project: str(o['project']),
  title_path: texts(o['title_path']),
})

/** Reads what stands where on one view. */
export const readViewMap = (body: unknown): ViewMap => {
  const o = asRecord(body)
  const problems = list(o['problems']).map(problem)
  return {
    view: str(o['view']),
    row: viewRow(asRecord(o['row'])),
    screens: list(o['screens']).map((s) => ({
      screen: num(s['screen']),
      viewport: size(s['viewport']),
      page: size(s['page']),
    })),
    controls: list(o['controls']).map((c) => mapControl(c, problems)),
    tests: list(o['tests']).map(test),
    opened: nums(o['opened']),
    problems,
    checked: o['checked'] === true,
  }
}

const rule = (o: Json): AccessRule => ({
  id: str(o['id']),
  tool: str(o['tool']),
  title: str(o['title']),
  severity: severity(o['severity']),
  wcag: list(o['wcag']).map((w) => ({
    number: str(w['number']),
    name: str(w['name']),
    level: str(w['level']),
  })),
  help_url: safeHref(str(o['help_url'])) ?? '',
  views: num(o['views']),
  problems: num(o['problems']),
})

const accessChange = (o: Json): AccessChange => ({
  fresh: num(o['new']),
  known: num(o['known']),
  unknown: num(o['unknown']),
  fixed: num(o['fixed']),
})

const bySeverity = (o: Json): SeverityCount[] =>
  [...severities, null].flatMap((s) => {
    const n = num(o[s ?? ''])
    return n > 0 ? [{ severity: s, count: n }] : []
  })

/** Reads the accessibility problems of a run. */
export const readRunAccess = (body: unknown): RunAccess => {
  const o = asRecord(body)
  return {
    ...facts(o),
    tools: list(o['tools']).map((t) => ({ name: str(t['name']), version: str(t['version']) })),
    total: orNull(o['total'], bySeverity),
    review: num(o['review']),
    checks: list(o['checks']).map((c) => ({
      view: str(c['view']),
      tool: str(c['tool']),
      checks: num(c['checks']),
      failed: num(c['failed']),
    })),
    rules: list(o['rules']).map(rule),
    problems: list(o['problems']).map(problem),
    fixed: list(o['fixed']).map(problem),
    change: orNull(o['change'], accessChange),
    can_read_detail: o['can_read_detail'] === true,
  }
}

/** Reads what the runs of a pull request changed on the interface. */
export const readPullInterface = (body: unknown): PullInterface => {
  const o = asRecord(body)
  return {
    repo: str(o['repo']),
    number: num(o['number']),
    runs: list(o['runs']).map((r) => ({
      run_id: num(r['run_id']),
      run_attempt: num(r['run_attempt']),
      workflow: str(r['workflow']),
      total: orNull(r['total'], count),
      base: orNull(r['base'], base),
      no_base: str(r['no_base']),
      change: orNull(r['change'], change),
      problems: numOrNull(r['problems']),
      accessibility: orNull(r['accessibility'], accessChange),
      gaps: texts(r['gaps']),
    })),
    reading: num(o['reading']),
  }
}

const surface = (o: Json): RunSurface => ({
  run_id: num(o['run_id']),
  run_attempt: num(o['run_attempt']),
  run_number: num(o['run_number']),
  at: str(o['at']),
  partial: o['partial'] === true,
  total: orNull(o['total'], count),
  unopened: num(o['unopened']),
  checked: num(o['checked']),
  problems: orNull(o['problems'], bySeverity),
})

const fleetRun = (o: Json) => ({
  repo: str(o['repo']),
  workflow: str(o['workflow']),
  run_id: num(o['run_id']),
  run_attempt: num(o['run_attempt']),
})

const fleetRepo = (o: Json): FleetRepo => ({
  repo: str(o['repo']),
  workflow: str(o['workflow']),
  runs: num(o['runs']),
  latest: orNull(o['latest'], surface),
  first: orNull(o['first'], count),
})

const point = (o: Json): FleetPoint => ({
  ...fleetRun(o),
  day: str(o['day']),
  share: numOrNull(o['share']),
  problems: numOrNull(o['problems']),
  partial: o['partial'] === true,
})

const newestRun = (o: Json) => ({ ...fleetRun(o), run_number: num(o['run_number']), at: str(o['at']) })

const fleetView = (o: Json): FleetView => ({ ...newestRun(o), ...count(o), view: str(o['view']) })

const fleetRule = (o: Json): FleetRule => ({
  ...newestRun(o),
  ...rule(o),
  runs: num(o['runs']),
  checked: num(o['checked']),
})

/** Reads the interface of the followed repositories over a time range. */
export const readFleetInterface = (body: unknown): FleetInterface => {
  const o = asRecord(body)
  const over = asRecord(o['coverage'])
  return {
    repos: list(o['repos']).map(fleetRepo),
    trend: list(o['trend']).map(point),
    views: list(o['views']).map(fleetView),
    rules: list(o['rules']).map(fleetRule),
    counts: {
      views: num(over['views']),
      untouched: num(over['views_untouched']),
      rules: num(over['rules']),
    },
    runs: num(over['runs']),
    runs_partial: num(over['runs_partial']),
    truncated: over['truncated'] === true,
    stored_history: over['stored_history'] === true,
  }
}
