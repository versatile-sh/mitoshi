import type { Pane } from '../../lib/board'
import type { Room } from '../../lib/boardLayout'
import { own } from '../../lib/own'
import type { TabItem } from '../../ui'

export type Shape = 'figure' | 'chart' | 'list'

/** Which code draws a panel; each is one piece that loads when a panel of it is on the board. */
export type Source = 'home'

/** The kind of question a panel answers, which is how the gallery sorts them. */
export type GroupId = 'results' | 'speed' | 'waiting' | 'cost' | 'repositories'

/** One panel a board can hold: its name, the question it answers, and `draws` for the one meant where its code draws several. */
export type PanelInfo = {
  title: string
  asks: string
  shape: Shape
  group: GroupId
  from: Source
  draws?: string
}

const of =
  (shape: Shape, from: Source) =>
  (group: GroupId, title: string, asks: string, draws?: string): PanelInfo => ({
    title,
    asks,
    shape,
    group,
    from,
    ...(draws ? { draws } : {}),
  })

const figure = of('figure', 'home')
const chart = of('chart', 'home')
const list = of('list', 'home')

const catalog = {
  'failure-rate': figure(
    'results',
    'Failure rate',
    'What share of the finished runs failed?',
    'tile-failure',
  ),
  'run-count': figure('results', 'Workflow runs', 'How many runs started in the time range?', 'tile-runs'),
  duration: figure('speed', 'Median duration', 'How long does a run usually take?', 'tile-p50'),
  wait: figure('waiting', 'Median queue wait', 'How long do runs wait for a runner?', 'tile-queue'),
  cost: figure('cost', 'Estimated cost', 'What did the runs cost at list prices?', 'tile-cost'),
  'branch-health': figure('results', 'Default branch success', 'Is the default branch green?', 'tile-health'),
  'time-to-green': figure(
    'results',
    'Time to green',
    'How long does the default branch stay red?',
    'tile-green',
  ),
  'in-flight': figure('waiting', 'In flight now', 'What is queued or running right now?', 'tile-flight'),
  'failed-today': figure('results', 'Failed, 24 h', 'How many runs failed in the last day?'),
  'success-week': figure('results', 'Success rate, 7 d', 'How many runs passed in the last week?'),
  'pr-count': figure('repositories', 'Open pull requests', 'How many pull requests are open?'),
  'runs-trend': chart('results', 'Runs by result', 'How did the runs end, day by day?'),
  'failure-trend': chart('results', 'Failure rate', 'Does the failure rate go up or down?'),
  'duration-trend': chart('speed', 'Run duration', 'Do runs get slower?'),
  'wait-trend': chart('waiting', 'Queue wait', 'When do runs wait for a runner?'),
  'duration-spread': chart(
    'speed',
    'Run duration distribution',
    'Do a few runs take much longer than the others?',
  ),
  'busy-hours': chart('waiting', 'When runs start', 'In which hours of the week do most runs start?'),
  'slow-repos': chart('speed', 'Slow and fragile', 'Which repositories are slow and fail often?'),
  slowest: chart('speed', 'Slowest workflows', 'Which workflows take the longest?'),
  attention: list('results', 'Needs attention', 'What fails now, and since when?'),
  'by-workflow': list('results', 'Runs by workflow', 'Which workflows fail the most?'),
  'repo-health': list('repositories', 'Health by repository', 'Which repositories need a look?'),
  repos: list('repositories', 'Repositories', 'How does each repository do?'),
  'recent-runs': list('results', 'Recent runs', 'What ran last?'),
  'open-prs': list('repositories', 'Open pull requests', 'Which pull requests wait for checks or a review?'),
} as const satisfies Record<string, PanelInfo>

export type PanelId = keyof typeof catalog

/** Every panel by its id, the name it is stored and configured with. */
export const panels: Readonly<Record<string, PanelInfo>> = catalog

/** The panel of an id, or undefined when this version of Mitoshi has none. */
export const panelOf = (id: string): PanelInfo | undefined => own(panels, id)

/** The id the code of a panel draws it with, which a placeholder or an error in its place must have too. */
export const drawnAs = (id: string): string => panelOf(id)?.draws ?? id

export const isFigure = (p: Pane): boolean => panelOf(p.panel)?.shape === 'figure'

const least: Record<Shape, Room> = {
  figure: { w: 9, h: 4.75 },
  chart: { w: 16, h: 8 },
  list: { w: 15, h: 7 },
}

/** The least room of a pane in rem. */
export const leastOf = (p: Pane): Room => least[panelOf(p.panel)?.shape ?? 'list']

/** The groups of the gallery in their order. */
export const groups: TabItem<GroupId>[] = [
  { value: 'results', label: 'Results' },
  { value: 'speed', label: 'Speed' },
  { value: 'waiting', label: 'Waiting' },
  { value: 'cost', label: 'Cost' },
  { value: 'repositories', label: 'Repositories' },
]

const labelOf = (group: GroupId): string => groups.find((g) => g.value === group)?.label ?? ''

/** A panel with its id, as the gallery lists it. */
export type Listed = PanelInfo & { id: string }

const listed: readonly Listed[] = Object.entries(panels).map(([id, info]) => Object.assign({ id }, info))

export const panelsOf = (group: GroupId): readonly Listed[] => listed.filter((p) => p.group === group)

const holds = (text: string, words: readonly string[]): boolean => {
  const all = text.toLowerCase()
  return words.every((w) => all.includes(w))
}

/** The panels that have every word of the query in their name, their question or their group, the ones with it in the name first. */
export const matching = (query: string): readonly Listed[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  const named = listed.filter((p) => holds(p.title, words))
  const about = listed.filter(
    (p) => !named.includes(p) && holds(`${p.title} ${p.asks} ${labelOf(p.group)}`, words),
  )
  return [...named, ...about]
}
