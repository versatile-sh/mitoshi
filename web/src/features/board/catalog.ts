import type { Pane } from '../../lib/board'
import type { Room } from '../../lib/boardLayout'
import { own } from '../../lib/own'

export type Shape = 'figure' | 'chart' | 'list'

/** Which code draws a panel; each is one piece that loads when a panel of it is on the board. */
export type Source = 'home'

/** One panel a board can hold: its name, the question it answers, and `draws` for the one meant where its code draws several. */
export type PanelInfo = {
  title: string
  asks: string
  shape: Shape
  from: Source
  draws?: string
}

const figure = (title: string, asks: string, draws?: string): PanelInfo => ({
  title,
  asks,
  shape: 'figure',
  from: 'home',
  ...(draws ? { draws } : {}),
})
const chart = (title: string, asks: string): PanelInfo => ({ title, asks, shape: 'chart', from: 'home' })
const list = (title: string, asks: string): PanelInfo => ({ title, asks, shape: 'list', from: 'home' })

const catalog = {
  'failure-rate': figure('Failure rate', 'What share of the finished runs failed?', 'tile-failure'),
  'run-count': figure('Workflow runs', 'How many runs started in the time range?', 'tile-runs'),
  duration: figure('Median duration', 'How long does a run usually take?', 'tile-p50'),
  wait: figure('Median queue wait', 'How long do runs wait for a runner?', 'tile-queue'),
  cost: figure('Estimated cost', 'What did the runs cost at list prices?', 'tile-cost'),
  'branch-health': figure('Default branch success', 'Is the default branch green?', 'tile-health'),
  'time-to-green': figure('Time to green', 'How long does the default branch stay red?', 'tile-green'),
  'in-flight': figure('In flight now', 'What is queued or running right now?', 'tile-flight'),
  'failed-today': figure('Failed, 24 h', 'How many runs failed in the last day?'),
  'success-week': figure('Success rate, 7 d', 'How many runs passed in the last week?'),
  'pr-count': figure('Open pull requests', 'How many pull requests are open?'),
  'runs-trend': chart('Runs by result', 'How did the runs end, day by day?'),
  'failure-trend': chart('Failure rate', 'Does the failure rate go up or down?'),
  'duration-trend': chart('Run duration', 'Do runs get slower?'),
  'wait-trend': chart('Queue wait', 'When do runs wait for a runner?'),
  'duration-spread': chart('Run duration distribution', 'Do a few runs take much longer than the others?'),
  'busy-hours': chart('When runs start', 'In which hours of the week do most runs start?'),
  'slow-repos': chart('Slow and fragile', 'Which repositories are slow and fail often?'),
  slowest: chart('Slowest workflows', 'Which workflows take the longest?'),
  attention: list('Needs attention', 'What fails now, and since when?'),
  'by-workflow': list('Runs by workflow', 'Which workflows fail the most?'),
  'repo-health': list('Health by repository', 'Which repositories need a look?'),
  repos: list('Repositories', 'How does each repository do?'),
  'recent-runs': list('Recent runs', 'What ran last?'),
  'open-prs': list('Open pull requests', 'Which pull requests wait for checks or a review?'),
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
