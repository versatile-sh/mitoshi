export const extensionKinds = ['detector', 'test-reader', 'sink', 'panel', 'prices', 'link'] as const
export type ExtensionKind = (typeof extensionKinds)[number]

export type ExtensionState = 'ok' | 'broken' | 'refused' | 'off'

export type ExtensionPart = { kind: ExtensionKind; id: string; title?: string; program?: boolean }

export type ExtensionDeed = {
  at: string
  kind: ExtensionKind
  part: string
  repo?: string
  run_id?: number
  what?: string
  count: number
  ms: number
  error?: string
}

export type ExtensionInfo = {
  name: string
  version?: string
  description?: string
  state: ExtensionState
  digest?: string
  loaded_at?: string
  adds: ExtensionPart[]
  programs: boolean
  pinned?: boolean
  problems: { file?: string; line?: number; message: string }[]
  running?: { version?: string; digest: string }
  did: {
    runs: number
    findings: number
    messages: number
    reports: number
    results: number
    errors: number
    ms: number
    recent: ExtensionDeed[] | null
  }
}

export type ExtensionTemplate = {
  kind: ExtensionKind
  program: boolean
  files: { name: string; text: string; exec?: boolean }[]
}

export type ExtensionsDoc = {
  enabled: boolean
  dir: string
  exists: boolean
  secrets: string
  programs: boolean
  pinned_only: boolean
  kept: boolean
  looked_at: string
  problem?: string
  extensions: ExtensionInfo[]
  templates: ExtensionTemplate[]
}

export const pageKinds = ['home', 'repository', 'run'] as const
export type PageKind = (typeof pageKinds)[number]

export const linkPages = ['repository', 'run', 'job', 'test', 'pull_request'] as const
export type LinkPage = (typeof linkPages)[number]

export const panelCharts = [
  'line',
  'area',
  'bars',
  'stack',
  'rank',
  'table',
  'heat',
  'histogram',
  'stat',
] as const
export type PanelChart = (typeof panelCharts)[number]

export type ExtensionPanel = {
  id: string
  extension: string
  title: string
  on: PageKind[]
  chart: PanelChart
  since_s: number
}

export type ExtensionLink = { id: string; extension: string; title: string; on: LinkPage[]; url: string }

export type PanelAnswer = {
  unit: string
  since: string
  until: string
  time?: boolean
  step_s?: number
  rows: string[]
  cols: string[]
  values: (number | null)[][]
  bins?: { from: number; to: number; count: number }[] | null
  counted: number
  left_out?: number
  coverage?: { runs_considered: number; runs_analysed: number; runs_failed: number }
}
