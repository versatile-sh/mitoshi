export const stepKinds = ['action', 'assert', 'group', 'hook'] as const
/** What a step is: something the test did, something it checked, a named group of steps, or a hook. */
export type StepKind = (typeof stepKinds)[number]

export const lineLevels = ['error', 'warn', 'info', 'debug', 'log'] as const
export type LineLevel = (typeof lineLevels)[number]

export const requestKinds = [
  'document',
  'stylesheet',
  'script',
  'image',
  'font',
  'media',
  'fetch',
  'websocket',
  'other',
] as const
export type RequestKind = (typeof requestKinds)[number]

export const replayParts = ['steps', 'pages', 'frames', 'console', 'requests', 'source'] as const
/** A part a recording may lack, or hold only in part. */
export type ReplayPart = (typeof replayParts)[number]

export type Point = { x: number; y: number }

/** A line of a source file; `file` counts from 1. */
export type Place = { file: number; line: number; column: number }

/** One thing the test did. `parent`, `before` and `after` count from 1 and are 0 for none; `near` says that its pages are those of the step before it. */
export type Step = {
  parent: number
  kind: StepKind
  name: string
  target: string
  start_ms: number
  end_ms: number
  open: boolean
  error: string
  before: number
  after: number
  near: boolean
  point: Point | null
  source: Place[]
  log: string[]
}

export type Snapshot = { at_ms: number; url: string; width: number; height: number }

export type Frame = { at_ms: number; width: number; height: number }

export type Line = {
  at_ms: number
  level: LineLevel
  text: string
  where: string
  uncaught: boolean
  test: boolean
}

export const timingParts = ['dns', 'connect', 'tls', 'send', 'wait', 'receive'] as const
export type TimingPart = (typeof timingParts)[number]

/** One request; `status` 0 is no answer, and a size or a time of -1 is not known. */
export type Request = {
  at_ms: number
  duration_ms: number
  method: string
  url: string
  kind: RequestKind
  status: number
  status_text: string
  failure: string
  sent_bytes: number
  size_bytes: number
  timing: Record<TimingPart, number>
}

export type SourceFile = { path: string; held: boolean }

/** One attempt of a test on one time line that starts at zero; `failed` is the step that broke it, counted from 1. */
export type Replay = {
  media: string
  tool: string
  version: string
  browser: string
  duration_ms: number
  failed: number
  steps: Step[]
  pages: Snapshot[]
  frames: Frame[]
  console: Line[]
  requests: Request[]
  files: SourceFile[]
  errors: string[]
  missing: ReplayPart[]
  cut: ReplayPart[]
}

/** Where a replay stands: at a step, on the page before it or on the one after it. */
export type Spot = { step: number; before: boolean }
