/** The views of the Trends tab of a repository; `extensions` is there only while an extension adds a panel to it. */
export type TrendsView = 'charts' | 'workflows' | 'health' | 'jobs' | 'runners' | 'queue' | 'extensions'

const views = [
  { value: 'charts', label: 'Charts' },
  { value: 'workflows', label: 'Workflows' },
  { value: 'health', label: 'Health' },
  { value: 'jobs', label: 'Jobs' },
  { value: 'runners', label: 'Runners' },
  { value: 'queue', label: 'Queue' },
  { value: 'extensions', label: 'Extensions' },
] as const satisfies readonly { value: TrendsView; label: string }[]

const homes: readonly [start: string, view: TrendsView][] = [
  ['trends-workflows', 'workflows'],
  ['trends-health', 'health'],
  ['trends-flaky', 'health'],
  ['trends-waste', 'health'],
  ['trends-jobs', 'jobs'],
  ['trends-runners', 'runners'],
  ['trends-queue', 'queue'],
  ['trends-saturation', 'queue'],
  ['queue-', 'queue'],
  ['x-', 'extensions'],
]

/** The view that holds a panel, so that a link to one panel opens with that panel on screen. */
export const viewOfPanel = (panel: string | null): TrendsView =>
  homes.find(([start]) => panel?.startsWith(start))?.[1] ?? 'charts'

/** The choices of the view selector. */
export const trendsViews = (extended: boolean): { value: TrendsView; label: string }[] =>
  views.filter((v) => v.value !== 'extensions' || extended)
