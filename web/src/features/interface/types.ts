import type { CoverageNote, Framework, Shards } from '../e2e/types'

export const severities = ['critical', 'serious', 'error', 'moderate', 'warning', 'minor', 'notice'] as const
/** How bad a problem is, in the word of the tool that found it and worst first: `error`, `warning` and `notice` come from pa11y, the others from axe. */
export type Severity = (typeof severities)[number]

export const changeStates = ['new', 'known', 'unknown'] as const
/** What something is against the base; `unknown` means that the base cannot tell. */
export type ChangeState = (typeof changeStates)[number]

/** Controls, and how many of them a test used. */
export type Count = { controls: number; used: number }

/** The run that an answer was compared with; `total` and `problems` are null when it has no such files. */
export type SurfaceBase = {
  run_id: number
  run_attempt: number
  run_number: number
  sha: string
  at: string
  partial: boolean
  total: Count | null
  problems: number | null
}

/** One control in a list. `view` is empty for one that several `views` share, which `on` names the first of; `tests` is how many tests used it, and `lost` says that a test used it in the base and none does here. */
export type ControlRow = {
  id: string
  view: string
  views: number
  on: string
  role: string
  name: string
  to: string
  test_id: string
  selector: string
  in: string
  count: number
  off: boolean
  tests: number
  state: ChangeState | null
  lost: boolean
}

/** One view of the application. `fresh` counts its controls that the base lacks and `untested` those of them without a test; both are null without a base, and `problems` is null when no tool checked the view. */
export type ViewRow = Count & {
  view: string
  tests: number
  state: ChangeState | null
  fresh: number | null
  untested: number | null
  problems: number | null
}

/** A view that no test opened, and the views with a link to it. */
export type Unopened = { view: string; from: string[] }

export type InterfaceChange = { fresh: number; untested: number; lost: number }

/** What an answer about a run was read from and what may be missing in it: `gaps` are reasons, `notes` tell what was left out. */
export type SurfaceFacts = {
  base: SurfaceBase | null
  no_base: string
  gaps: string[]
  notes: CoverageNote[]
  sources: string[]
}

/** Which controls the tests of a run used. `total` is null when the run left no such files, and `change` when there is nothing to compare with. */
export type RunInterface = SurfaceFacts & {
  tools: string[]
  tests: number
  total: Count | null
  shared: Count
  views: ViewRow[]
  controls: ControlRow[]
  unopened: Unopened[]
  shards: Shards | null
  change: InterfaceChange | null
}

export type SurfaceTest = {
  id: string
  tool: Framework
  spec: string
  project: string
  title_path: string[]
}

/** A left, a top, a width and a height in CSS pixels, from the corner of the page. */
export type Box = readonly [number, number, number, number]

export type PixelSize = readonly [number, number]

/** Where a control stood on a screen; `look` says that it stood there in the one look at the view that had the most controls, whose boxes fit together. */
export type Place = { screen: number; box: Box; look: boolean }

/** One control on the map of a view, with its place on each screen. The tests that used it, the problems about it and the `doubts`, which the tool leaves for a person to judge, are indexes of the lists of the map. */
export type MapControl = ControlRow & {
  shared: boolean
  places: Place[]
  used_by: number[]
  problems: number[]
  doubts: number[]
}

/** A size of the window that the view was seen at, with the size of the whole page. */
export type MapScreen = { screen: number; viewport: PixelSize; page: PixelSize }

/** What stands where on one view; `opened` are the tests that saw it, and `checked` says that an accessibility tool looked at it. */
export type ViewMap = {
  view: string
  row: ViewRow
  screens: MapScreen[]
  controls: MapControl[]
  tests: SurfaceTest[]
  opened: number[]
  problems: AccessProblem[]
  checked: boolean
}

export type AccessPlace = { view: string; control: string; state: ChangeState | null }

/** One rule about one element, however many views have that element. `review` means that the tool leaves it for a person to judge, and `message` is empty for a reader who may not see it. */
export type AccessProblem = {
  id: string
  rule: string
  tool: string
  severity: Severity | null
  role: string
  name: string
  selector: string
  message: string
  count: number
  review: boolean
  tests: number
  state: ChangeState | null
  places: AccessPlace[]
}

export type Criterion = { number: string; name: string; level: string }

/** A rule that found something, on how many views and elements; `help_url` is empty unless the maker of the tool documents the rule there. */
export type AccessRule = {
  id: string
  tool: string
  title: string
  severity: Severity | null
  wcag: Criterion[]
  help_url: string
  views: number
  problems: number
}

export type AccessTool = { name: string; version: string }

/** How often one tool checked one view, and how many times it could not. */
export type AccessCheck = { view: string; tool: string; checks: number; failed: number }

export type AccessChange = { fresh: number; known: number; unknown: number; fixed: number }

/** How many problems have one severity, null for those that the tool did not rate. */
export type SeverityCount = { severity: Severity | null; count: number }

/** The accessibility problems of the pages that a run checked. `total` counts them by severity, worst first, and is null without results; `fixed` are of the base. */
export type RunAccess = SurfaceFacts & {
  tools: AccessTool[]
  total: SeverityCount[] | null
  review: number
  checks: AccessCheck[]
  rules: AccessRule[]
  problems: AccessProblem[]
  fixed: AccessProblem[]
  change: AccessChange | null
  can_read_detail: boolean
}

/** What one run of a pull request changed on the interface; a part is null when the run left no such files. */
export type PullRunInterface = {
  run_id: number
  run_attempt: number
  workflow: string
  total: Count | null
  base: SurfaceBase | null
  no_base: string
  change: InterfaceChange | null
  problems: number | null
  accessibility: AccessChange | null
  gaps: string[]
}

export type PullInterface = { repo: string; number: number; runs: PullRunInterface[]; reading: number }

export type RunSurface = {
  run_id: number
  run_attempt: number
  run_number: number
  at: string
  partial: boolean
  total: Count | null
  unopened: number
  checked: number
  problems: SeverityCount[] | null
}

/** One workflow of a repository over the time range, with its newest and its first run; `problems` of a run are null when no tool checked its pages. */
export type FleetRepo = {
  repo: string
  workflow: string
  runs: number
  latest: RunSurface | null
  first: Count | null
}

type FleetRun = { repo: string; workflow: string; run_id: number; run_attempt: number }

/** The last run of a day of one workflow; `share` is null without interface files and `problems` without accessibility results. */
export type FleetPoint = FleetRun & {
  day: string
  share: number | null
  problems: number | null
  partial: boolean
}

/** The newest run of a workflow, which a row about it speaks of. */
type NewestRun = FleetRun & { run_number: number; at: string }

export type FleetView = NewestRun & Count & { view: string }

/** A rule over the runs of a workflow: it found something in `runs` of the `checked` ones. */
export type FleetRule = NewestRun & AccessRule & { runs: number; checked: number }

/** How long the whole lists are, of which an answer has the first rows; `untouched` are the views without a used control. */
export type FleetCounts = { views: number; untouched: number; rules: number }

export type FleetInterface = {
  repos: FleetRepo[]
  trend: FleetPoint[]
  views: FleetView[]
  rules: FleetRule[]
  counts: FleetCounts
  runs: number
  runs_partial: number
  truncated: boolean
  stored_history: boolean
}
