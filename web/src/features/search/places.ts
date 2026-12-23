import { href, type Route } from '../../app/route'
import { shortRepo } from '../../lib/repo'
import type { RunView } from '../../model/types'
import { navPages, navRoute } from '../../shell/nav'
import type { IconName, PaletteItem } from '../../ui'
import { openHelp } from '../help/helpStore'
import { runTabLabel, withTab, type RunRoute, type RunTab } from '../run/tabs'
import { repoTabLabel, tabsOf } from '../scope/tabs'
import type { SettingsDoc } from '../settings/model'
import { openSetting } from '../settings/settingAnchor'
import { settingEntries, settingHref } from '../settings/settingIndex'
import { settingsTabInfo, type SettingsReader } from '../settings/tabs'
import { entryOf, line, type Entry } from './entry'

/** What a page was called before; whoever still looks for that finds it. */
const oldNames: Partial<Record<(typeof navPages)[number]['id'], string>> = {
  tuning: 'Tuning',
  queue: 'Queue time',
  runners: 'Runner sizes',
  storage: 'Caches and storage',
  cost: 'CI cost',
}

/** Every page of the menu; an old name and the sentence that explains a page find it too. */
export const pageEntries = (): Entry[] =>
  navPages.map((page) =>
    entryOf({
      id: `page:${page.id}`,
      label: page.label,
      icon: page.icon,
      kind: 'Page',
      to: href(navRoute(page.id)),
      names: [oldNames[page.id]].flatMap((name) => name ?? []),
      about: page.description,
    }),
  )

type Tab = { label: string; route: Route; icon: IconName; names?: readonly string[] }

const tabEntries = (of: string, tabs: readonly Tab[]): Entry[] =>
  tabs.map(({ label, route, icon, names }) => {
    const to = href(route)
    return entryOf({ id: `tab:${to}`, label, detail: of, icon, kind: 'Tab', to, names })
  })

/** The tabs of the pages that have some, beside the one each page opens on. */
export const pageTabEntries = (): Entry[] => [
  ...tabEntries('Home', [
    { label: 'Trends', route: { name: 'overview', tab: 'trends' }, icon: 'trend' },
    { label: 'Health', route: { name: 'overview', tab: 'health' }, icon: 'repo' },
    { label: 'Breakdown', route: { name: 'overview', tab: 'breakdown' }, icon: 'chart' },
  ]),
  ...tabEntries('Test results', [
    { label: 'Suites', route: { name: 'e2e', tab: 'suites' }, icon: 'flask' },
    { label: 'Runs with tests', route: { name: 'e2e', tab: 'runs' }, icon: 'workflow' },
    { label: 'Failing tests', route: { name: 'e2e', tab: 'failing' }, icon: 'x-circle' },
    { label: 'Slowest tests', route: { name: 'e2e', tab: 'slowest' }, icon: 'clock' },
    { label: 'Errors', route: { name: 'e2e', tab: 'errors' }, icon: 'alert' },
  ]),
  ...tabEntries('What to change', [
    { label: 'What if', route: { name: 'tuning', tab: 'what-if' }, icon: 'sliders' },
  ]),
  ...tabEntries('Alerting', [
    {
      label: 'Destinations',
      route: { name: 'alerting', tab: 'sinks' },
      icon: 'bell',
      names: ['sinks in the configuration file'],
    },
    { label: 'Lately', route: { name: 'alerting', tab: 'lately' }, icon: 'clock' },
  ]),
]

const repoTabIcon = {
  overview: 'repo',
  runs: 'workflow',
  workflows: 'workflow',
  prs: 'pr',
  insights: 'spark',
  failures: 'x-circle',
  logs: 'logs',
  trends: 'trend',
} as const

/** The tabs of one repository after its overview, which is the repository itself. */
export const repoTabEntries = (repo: string, org: string): Entry[] =>
  tabEntries(
    shortRepo(repo, org),
    tabsOf(repo)
      .filter((tab) => tab !== 'overview')
      .map((tab) => ({
        label: repoTabLabel[tab],
        route: { name: 'repo', repo, tab },
        icon: repoTabIcon[tab],
      })),
  )

const runTabIcon: Readonly<Record<RunTab, IconName>> = {
  summary: 'home',
  canvas: 'workflow',
  graph: 'chart',
  jobs: 'list',
  insights: 'spark',
  failures: 'x-circle',
  tests: 'flask',
  shards: 'grid',
  compare: 'sliders',
  workflow: 'file',
  artifacts: 'download',
}

const runTabsOf = (view: RunView | undefined): RunTab[] => [
  'summary',
  'canvas',
  'graph',
  'jobs',
  ...(view?.shards?.length ? (['shards'] as const) : []),
  ...(view?.run.workflow_path ? (['workflow'] as const) : []),
  'failures',
  'insights',
  'tests',
  ...(view?.run.provider === 'github' ? (['artifacts'] as const) : []),
]

/** The tabs of the page on screen, when it is a run or a pull request. */
export const screenTabEntries = (route: Route, view: RunView | undefined): Entry[] => {
  if (route.name === 'run') {
    const page: RunRoute = route
    return tabEntries(
      'This run',
      runTabsOf(view).map((tab) => ({
        label: runTabLabel[tab],
        route: withTab(page, tab, undefined, true),
        icon: runTabIcon[tab],
      })),
    )
  }
  if (route.name !== 'pr') return []
  const { repo, number } = route
  return tabEntries(`#${number}`, [
    { label: 'Overview', route: { name: 'pr', repo, number }, icon: 'pr' },
    { label: 'Pipeline', route: { name: 'pr', repo, number, tab: 'pipeline' }, icon: 'workflow' },
    { label: 'Tests', route: { name: 'pr', repo, number, tab: 'tests' }, icon: 'flask' },
    { label: 'Files', route: { name: 'pr', repo, number, tab: 'files' }, icon: 'code' },
  ])
}

/** Every setting this person may change, and the sections that hold them; a single setting stands behind a page that fits as well. */
export const settingEntriesOf = (who: SettingsReader, doc: SettingsDoc | null | undefined): Entry[] =>
  settingEntries(who, doc).map((setting) => {
    const { label, icon } = settingsTabInfo(setting.tab)
    return entryOf({
      id: `setting:${setting.tab}:${setting.id ?? ''}`,
      label: setting.label,
      detail: line('Settings', setting.id ? label : null),
      icon,
      kind: 'Setting',
      to: settingHref(setting),
      fact: setting.words,
      about: setting.about,
      behind: Number(setting.id !== undefined),
      onSelect: () => openSetting(setting),
    })
  })

const isQuestion = (text: string): boolean =>
  /^(?:how|what|why|where|when|which|who|can|does|do|is|are)\s|\?$/i.test(text)

/** The places that look further for a text than the names the search knows, Help first for a question; `alone` says that nothing else was found. */
export const furtherItems = (text: string, alone: boolean): PaletteItem[] => {
  const group = alone ? { group: 'Nothing here has that name' } : {}
  const help: PaletteItem = {
    id: 'further:help',
    label: `Look for “${text}” in Help`,
    icon: 'search',
    onSelect: () => openHelp({ find: text }),
    ...group,
  }
  const pages: PaletteItem[] = [
    {
      id: 'further:runs',
      label: `Look for “${text}” in every run`,
      icon: 'search',
      to: href({ name: 'runs', q: text }),
      ...group,
    },
    {
      id: 'further:logs',
      label: `Look for “${text}” in the logs`,
      icon: 'search',
      to: href({ name: 'pick', tab: 'logs', query: new URLSearchParams({ q: text }).toString() }),
      ...group,
    },
  ]
  return isQuestion(text) ? [help, ...pages] : [...pages, help]
}
