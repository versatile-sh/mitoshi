import type {
  AccessProblem,
  AccessRule,
  ControlRow,
  FleetInterface,
  FleetPoint,
  FleetRepo,
  FleetRule,
  FleetView,
  MapControl,
  PullRunInterface,
  RunAccess,
  RunInterface,
  SurfaceBase,
  ViewMap,
  ViewRow,
} from './types'

export const base = (over: Partial<SurfaceBase> = {}): SurfaceBase => ({
  run_id: 41,
  run_attempt: 1,
  run_number: 7,
  sha: 'abc1234',
  at: '2026-12-18T09:00:00Z',
  partial: false,
  total: { controls: 10, used: 5 },
  problems: 3,
  ...over,
})

export const control = (over: Partial<ControlRow> = {}): ControlRow => ({
  id: 'c1',
  view: '/cart',
  views: 1,
  on: '',
  role: 'button',
  name: 'Pay',
  to: '',
  test_id: '',
  selector: '',
  in: '',
  count: 1,
  off: false,
  tests: 0,
  state: null,
  lost: false,
  ...over,
})

export const mapControl = (over: Partial<MapControl> = {}): MapControl => ({
  ...control(over),
  shared: false,
  places: [{ screen: 0, box: [0, 0, 10, 10], look: true }],
  used_by: [],
  problems: [],
  doubts: [],
  ...over,
})

export const viewRow = (over: Partial<ViewRow> = {}): ViewRow => ({
  view: '/cart',
  controls: 4,
  used: 1,
  tests: 2,
  state: null,
  fresh: null,
  untested: null,
  problems: null,
  ...over,
})

export const problem = (over: Partial<AccessProblem> = {}): AccessProblem => ({
  id: 'p1',
  rule: 'color-contrast',
  tool: 'axe',
  severity: 'serious',
  role: 'button',
  name: 'Pay',
  selector: '',
  message: '',
  count: 1,
  review: false,
  tests: 1,
  state: null,
  places: [{ view: '/cart', control: 'c1', state: null }],
  ...over,
})

export const rule = (over: Partial<AccessRule> = {}): AccessRule => ({
  id: 'color-contrast',
  tool: 'axe',
  title: 'Text must have enough contrast',
  severity: 'serious',
  wcag: [{ number: '1.4.3', name: 'Contrast (Minimum)', level: 'AA' }],
  help_url: 'https://dequeuniversity.com/rules/axe/4.10/color-contrast',
  views: 1,
  problems: 1,
  ...over,
})

const facts = { base: null, no_base: 'no_run', gaps: [], notes: [], sources: ['interface.zip'] }

export const runInterface = (over: Partial<RunInterface> = {}): RunInterface => ({
  ...facts,
  tools: ['playwright'],
  tests: 2,
  total: { controls: 4, used: 1 },
  shared: { controls: 0, used: 0 },
  views: [viewRow()],
  controls: [control()],
  unopened: [],
  shards: null,
  change: null,
  ...over,
})

export const runAccess = (over: Partial<RunAccess> = {}): RunAccess => ({
  ...facts,
  tools: [{ name: 'axe-core', version: '4.10.0' }],
  total: [{ severity: 'serious', count: 1 }],
  review: 0,
  checks: [{ view: '/cart', tool: 'axe', checks: 1, failed: 0 }],
  rules: [rule()],
  problems: [problem()],
  fixed: [],
  change: null,
  can_read_detail: true,
  ...over,
})

export const viewMap = (over: Partial<ViewMap> = {}): ViewMap => ({
  view: '/cart',
  row: viewRow(),
  screens: [{ screen: 0, viewport: [1280, 720], page: [1280, 2000] }],
  controls: [mapControl()],
  tests: [
    { id: 't1', tool: 'playwright', spec: 'cart.spec.ts', project: 'chromium', title_path: ['Cart', 'pays'] },
  ],
  opened: [0],
  problems: [],
  checked: false,
  ...over,
})

export const pullRun = (over: Partial<PullRunInterface> = {}): PullRunInterface => ({
  run_id: 42,
  run_attempt: 1,
  workflow: 'e2e',
  total: { controls: 10, used: 5 },
  base: base(),
  no_base: '',
  change: { fresh: 0, untested: 0, lost: 0 },
  problems: 3,
  accessibility: { fresh: 0, known: 3, unknown: 0, fixed: 0 },
  gaps: [],
  ...over,
})

export const fleetRepo = (over: Partial<FleetRepo> = {}): FleetRepo => ({
  repo: 'o/shop',
  workflow: 'e2e',
  runs: 3,
  latest: {
    run_id: 9,
    run_attempt: 1,
    run_number: 3,
    at: '2026-12-18T09:00:00Z',
    partial: false,
    total: { controls: 10, used: 5 },
    unopened: 0,
    checked: 2,
    problems: [{ severity: 'serious', count: 1 }],
  },
  first: { controls: 10, used: 4 },
  ...over,
})

export const fleetPoint = (over: Partial<FleetPoint> = {}): FleetPoint => ({
  day: '2026-12-18',
  repo: 'o/shop',
  workflow: 'e2e',
  run_id: 9,
  run_attempt: 1,
  share: 0.5,
  problems: 1,
  partial: false,
  ...over,
})

const newest = {
  repo: 'o/shop',
  workflow: 'e2e',
  run_id: 9,
  run_attempt: 1,
  run_number: 3,
  at: '2026-12-18T09:00:00Z',
}

export const fleetView = (over: Partial<FleetView> = {}): FleetView => ({
  ...newest,
  view: '/cart?step=2',
  controls: 8,
  used: 1,
  ...over,
})

export const fleetRule = (over: Partial<FleetRule> = {}): FleetRule => ({
  ...newest,
  ...rule(),
  runs: 3,
  checked: 4,
  ...over,
})

export const fleetInterface = (over: Partial<FleetInterface> = {}): FleetInterface => ({
  repos: [fleetRepo(), fleetRepo({ repo: 'o/bank' })],
  trend: [fleetPoint(), fleetPoint({ repo: 'o/bank' })],
  views: [fleetView()],
  rules: [fleetRule({ repo: 'o/bank', run_id: 11, run_attempt: 2 })],
  counts: { views: 1, untouched: 0, rules: 1 },
  runs: 7,
  runs_partial: 1,
  truncated: false,
  stored_history: true,
  ...over,
})
