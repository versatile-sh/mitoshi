import type { RefClass, RunSummary } from '../model/types'

export const refClasses: readonly RefClass[] = ['default', 'pr', 'other']

export const refLabel: Record<RefClass, string> = {
  default: 'Default branch',
  pr: 'Pull request',
  other: 'Other',
}

const PULL_EVENTS: ReadonlySet<string> = new Set([
  'pull_request',
  'pull_request_target',
  'pull_request_review',
  'pull_request_review_comment',
  'merge_group',
])

const ASSUMED_DEFAULTS: ReadonlySet<string> = new Set(['main', 'master', 'trunk'])

export const isRefClass = (v: string): v is RefClass => refClasses.some((c) => c === v)

/** Where a run came from: pull request and merge queue events are `pr`, scheduled runs and the default branch are `default`; with no known default branch main, master and trunk count. The twin of `model.RefClass` in Go. */
export const classify = (event: string, branch: string, defaultBranch = ''): RefClass => {
  if (PULL_EVENTS.has(event)) return 'pr'
  if (event === 'schedule') return 'default'
  if (defaultBranch !== '') return branch === defaultBranch ? 'default' : 'other'
  return ASSUMED_DEFAULTS.has(branch.toLowerCase()) ? 'default' : 'other'
}

/** The ref class the server stamped on a run, or the same rule applied locally for a row cached before the server knew it. */
export const refClassOf = (r: Pick<RunSummary, 'ref_class' | 'event' | 'branch'>): RefClass =>
  r.ref_class !== undefined && isRefClass(r.ref_class) ? r.ref_class : classify(r.event ?? '', r.branch ?? '')
