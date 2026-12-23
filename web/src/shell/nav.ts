import type { Route } from '../app/route'
import type { IconName } from '../ui'

export type NavId =
  | 'overview'
  | 'repos'
  | 'prs'
  | 'runs'
  | 'failures'
  | 'insights'
  | 'tests'
  | 'performance'
  | 'logs'
  | 'alerting'
  | 'settings'

export type NavViewId =
  | 'runs'
  | 'local'
  | 'e2e'
  | 'flaky'
  | 'profile'
  | 'interface'
  | 'trends'
  | 'queue'
  | 'cost'
  | 'delivery'
  | 'tuning'
  | 'runners'
  | 'storage'
  | 'waste'

type NavPage = { label: string; description: string; icon: IconName }

/** One of the pages behind a menu entry: `label` is its name in the search, `short` the one on the switch beside the title. */
export type NavView = NavPage & { id: NavViewId; short: string }

export type NavItem = NavPage & { id: NavId; views?: NavView[] }

export type NavGroup = { id: string; label?: string; items: NavItem[] }

/** The menu: pages that answer the same question share an entry and become its views. */
export const navGroups: NavGroup[] = [
  {
    id: 'home',
    items: [
      {
        id: 'overview',
        label: 'Home',
        description: 'Runs, failures, duration and cost of every followed repository at a glance.',
        icon: 'home',
      },
    ],
  },
  {
    id: 'pipelines',
    label: 'Pipelines',
    items: [
      {
        id: 'repos',
        label: 'Repositories',
        description: 'The state of every followed repository: what is broken and why, and what gets slower.',
        icon: 'repo',
      },
      {
        id: 'prs',
        label: 'Pull requests',
        description: 'Every open pull request of the followed repositories with the state of their checks.',
        icon: 'pr',
      },
      {
        id: 'runs',
        label: 'Runs',
        description: 'Workflow runs of every followed repository, newest first, with jobs and steps.',
        icon: 'workflow',
        views: [
          {
            id: 'runs',
            label: 'Runs',
            short: 'CI',
            description: 'Workflow runs of every followed repository, newest first, with jobs and steps.',
            icon: 'workflow',
          },
          {
            id: 'local',
            label: 'Local runs',
            short: 'Local',
            description: 'Commands you ran on this machine, measured like any other run.',
            icon: 'terminal',
          },
        ],
      },
    ],
  },
  {
    id: 'quality',
    label: 'Quality',
    items: [
      {
        id: 'failures',
        label: 'Failures',
        description: 'Why runs fail across every followed repository, and what is red now.',
        icon: 'x-circle',
      },
      {
        id: 'insights',
        label: 'Insights',
        description: 'What to fix first across every followed repository, ranked by the time it costs.',
        icon: 'spark',
      },
      {
        id: 'tests',
        label: 'Tests',
        description:
          'Results, flaky tests and test speed of every followed repository, for every test stack.',
        icon: 'flask',
        views: [
          {
            id: 'e2e',
            label: 'Test results',
            short: 'Results',
            description:
              'How the test suites of every followed repository are doing: runs, files, tests and errors of every stack over time.',
            icon: 'flask',
          },
          {
            id: 'flaky',
            label: 'Flaky tests',
            short: 'Flaky',
            description:
              'Tests that failed and passed on the same commit, ranked, with their history and quarantine.',
            icon: 'alert',
          },
          {
            id: 'profile',
            label: 'Test speed',
            short: 'Speed',
            description:
              'Slowest, most variable, regressed and failing tests, and the time each package takes.',
            icon: 'cpu',
          },
          {
            id: 'interface',
            label: 'Interface',
            short: 'Interface',
            description:
              'Which controls of the interface the browser tests use, and the accessibility problems of the pages they open.',
            icon: 'pointer',
          },
        ],
      },
    ],
  },
  {
    id: 'observe',
    label: 'Observe',
    items: [
      {
        id: 'performance',
        label: 'Performance',
        description:
          'What to change first to make CI faster, and the duration, waiting time, waste, cost and delivery behind it.',
        icon: 'trend',
        views: [
          {
            id: 'tuning',
            label: 'What to change',
            short: 'What to change',
            description:
              'The changes to the workflow files that save the most waiting, and where the machine time goes.',
            icon: 'grid',
          },
          {
            id: 'trends',
            label: 'Trends',
            short: 'Trends',
            description:
              'How long workflows take and how often they succeed over time, per repository and workflow, and since when.',
            icon: 'trend',
          },
          {
            id: 'queue',
            label: 'Queue',
            short: 'Queue',
            description:
              'How long jobs wait for a runner, when, and how many runners would be enough, across every repository.',
            icon: 'clock',
          },
          {
            id: 'runners',
            label: 'Runners',
            short: 'Runners',
            description: 'The processor and memory each job used, and the smallest runner that fits it.',
            icon: 'cpu',
          },
          {
            id: 'storage',
            label: 'Caches',
            short: 'Caches',
            description:
              'How close each repository is to losing caches, whether a cache pays, and what the artifacts take.',
            icon: 'disk',
          },
          {
            id: 'waste',
            label: 'Waste',
            short: 'Waste',
            description: 'The machine time that bought nothing: overtaken runs, retries and repeated steps.',
            icon: 'slash',
          },
          {
            id: 'cost',
            label: 'Cost',
            short: 'Cost',
            description:
              'Cost per day by repository, workflow and runner class, the month against its budget and the money lost.',
            icon: 'dollar',
          },
          {
            id: 'delivery',
            label: 'Delivery',
            short: 'Delivery',
            description:
              'How often you deploy, how long a change takes to get there, how often it fails and how long a repair takes.',
            icon: 'merge',
          },
        ],
      },
      {
        id: 'logs',
        label: 'Logs',
        description: 'Search the job logs of every followed repository; it opens with the newest errors.',
        icon: 'logs',
      },
      {
        id: 'alerting',
        label: 'Alerting',
        description: 'Rules and detectors, the destinations of alerts, and what both did lately.',
        icon: 'bell',
      },
    ],
  },
]

export const settingsItem: NavItem = {
  id: 'settings',
  label: 'Settings',
  description: 'Followed repositories, polling, detectors, display, data, tokens and integrations.',
  icon: 'sliders',
}

const navItems: NavItem[] = [...navGroups.flatMap((g) => g.items), settingsItem]

/** Every page of the menu by its own name: an entry with views gives one page for each of them. */
export const navPages: (NavPage & { id: NavId | NavViewId })[] = navItems.flatMap(
  (i): (NavPage & { id: NavId | NavViewId })[] => i.views ?? [i],
)

export const navPage = (id: NavId | NavViewId): NavPage | undefined =>
  navPages.find((p) => p.id === id) ?? navItems.find((i) => i.id === id)

/** The page a route opens, by the name it has in the menu or on a switch. */
const pageIdOf = (r: Route): NavId | NavViewId => {
  switch (r.name) {
    case 'run':
      return 'runs'
    case 'pr':
      return 'prs'
    case 'alerting':
    case 'rules':
    case 'sinks':
      return 'alerting'
    case 'login':
    case 'setup':
    case 'notfound':
      return 'overview'
    case 'repo':
      return 'repos'
    case 'pick':
      return r.tab
    case 'tuning':
      return r.tab === 'runners' || r.tab === 'storage' || r.tab === 'waste' ? r.tab : r.name
    default:
      return r.name
  }
}

const entryOf = (id: NavId | NavViewId): NavItem | undefined =>
  navItems.find((i) => i.id === id || i.views?.some((v) => v.id === id))

/** The menu entry a route belongs to; none for an address that names no page. */
export const navIdOf = (r: Route): NavId | null =>
  r.name === 'notfound' ? null : (entryOf(pageIdOf(r))?.id ?? 'overview')

/** The name and icon of the page a route opens. */
export const navPageOf = (r: Route): NavPage | undefined => navPage(pageIdOf(r))

/** The entry that a page is one of the views of; nothing for a page that is the whole of its entry. */
export const navEntryOf = (r: Route): NavPage | undefined => {
  const id = pageIdOf(r)
  const entry = entryOf(id)
  return entry?.views?.some((v) => v.id === id) ? entry : undefined
}

export const navRoute = (id: NavId | NavViewId): Route => {
  switch (id) {
    case 'insights':
    case 'logs':
      return { name: 'pick', tab: id }
    case 'tests':
    case 'e2e':
      return { name: 'e2e' }
    case 'performance':
      return { name: 'tuning' }
    case 'runners':
    case 'storage':
    case 'waste':
      return { name: 'tuning', tab: id }
    default:
      return { name: id }
  }
}

export type NavSwitch = {
  id: NavId
  title: string
  value: NavViewId
  views: { value: NavViewId; label: string; route: Route }[]
}

/** The switch between the pages that share the menu entry of a route. */
export const navSwitchOf = (r: Route): NavSwitch | null => {
  if (r.name === 'run' || r.name === 'repo' || (r.name === 'e2e' && 'test' in r)) return null
  const id = pageIdOf(r)
  const entry = entryOf(id)
  const open = entry?.views?.find((v) => v.id === id)
  if (!entry?.views || !open) return null
  return {
    id: entry.id,
    title: entry.label,
    value: open.id,
    views: entry.views.map((v) => ({ value: v.id, label: v.short, route: navRoute(v.id) })),
  }
}
