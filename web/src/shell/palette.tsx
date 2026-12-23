import type { ReactNode } from 'react'
import { href, type Route } from '../app/route'
import { ranges, rangeLabel, type Range } from '../app/range'
import { runIdLabel, runName } from '../lib/runName'
import { orgLabel, sameOrg } from '../lib/workspace'
import { settingsSectionInfos } from '../features/settings/tabs'
import type { RunSummary } from '../model/types'
import { Icon, StatusIcon, type PaletteItem } from '../ui'
import { githubRoute } from './githubLink'
import { navPages, navRoute } from './nav'

export type PaletteContext = {
  repos: string[]
  runs: RunSummary[]
  favourites: string[]
  reposOnly: boolean
  repoMark?: (repo: string) => ReactNode
  repo: string
  orgs: string[]
  org: string
  isAdmin: boolean
  dark: boolean
  favourite: boolean
  hasAnalysis: boolean
  collapsible: boolean
  ai: boolean
}

export type PaletteHandlers = {
  go: (hash: string) => void
  toggleTheme: () => void
  toggleFavourite: (repo: string) => void
  switchOrg: (org: string) => void
  toggleSidebar: () => void
  copyAnalysis: () => void
  showHelp: () => void
  askAssistant: () => void
  refresh: () => void
  setRange: (r: Range) => void
}

export const LIMIT = 40
/** What a typed search lists: the best answers that fit the sheet, so a key never draws rows nobody sees. */
export const MATCH_LIMIT = 14

const RUN_LIMIT = 8
const RUN_ID_DIGITS = 7
const EXACT_NUMBER_BONUS = 5

const FAVOURITES = 'Favourites'
const REPOSITORIES = 'Repositories'

export const rank = (query: string, label: string, detail = ''): number | null => {
  const tokens = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return 0
  const head = label.toLowerCase()
  const tail = detail.toLowerCase()
  let score = 0
  for (const t of tokens) {
    const at = head.indexOf(t)
    if (at !== -1) score += at === 0 ? 0 : 1 + at / 100
    else {
      const rest = tail.indexOf(t)
      if (rest === -1) return null
      score += 10 + rest / 100
    }
  }
  return score
}

export const numericTarget = (query: string): number | null => {
  const m = /^#?(\d{1,15})$/.exec(query.trim())
  if (!m) return null
  const n = Number(m[1])
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

export const buildItems = (ctx: PaletteContext, h: PaletteHandlers): PaletteItem[] => {
  const pages: PaletteItem[] = [
    ...navPages.map((i) => ({
      id: `page:${i.id}`,
      group: 'Pages',
      label: i.label,
      detail: i.description,
      icon: i.icon,
      onSelect: () => h.go(href(navRoute(i.id))),
    })),
    ...settingsSectionInfos
      .filter((p) => !p.admin || ctx.isAdmin)
      .map((p) => ({
        id: `page:${p.value}`,
        group: 'Pages',
        label: p.label,
        detail: p.description,
        icon: p.icon,
        onSelect: () => h.go(href({ name: 'settings', tab: p.value })),
      })),
  ]
  const starred = new Set(ctx.favourites.map((r) => r.toLowerCase()))
  const repos: PaletteItem[] = ctx.repos.flatMap((r) => {
    const favourite = starred.has(r.toLowerCase())
    const open: PaletteItem = {
      id: `repo:${r}`,
      group: favourite ? FAVOURITES : REPOSITORIES,
      label: r,
      detail: 'Overview',
      icon: 'repo',
      ...(ctx.repoMark ? { mark: ctx.repoMark(r) } : {}),
      ...(favourite ? { trailing: <Icon name="star" className="fav-mark" label="Favourite" /> } : {}),
      onSelect: () => h.go(href({ name: 'repo', repo: r, tab: 'overview' })),
    }
    if (ctx.reposOnly) return [open]
    return [
      open,
      {
        id: `prs:${r}`,
        group: 'Pull requests',
        label: `${r} pull requests`,
        detail: 'Pull requests',
        icon: 'pr' as const,
        onSelect: () => h.go(href({ name: 'prs', repo: r })),
      },
    ]
  })
  const actions: PaletteItem[] = [
    {
      id: 'act:theme',
      group: 'Actions',
      label: ctx.dark ? 'Switch to light theme' : 'Switch to dark theme',
      icon: ctx.dark ? 'sun' : 'moon',
      onSelect: h.toggleTheme,
    },
    ...ctx.orgs
      .filter((o) => !sameOrg(o, ctx.org))
      .map((o) => ({
        id: `org:${o}`,
        group: 'Actions',
        label: `Switch to ${orgLabel(o)}`,
        detail: 'Organization',
        icon: 'org' as const,
        onSelect: () => h.switchOrg(o),
      })),
    { id: 'act:refresh', group: 'Actions', label: 'Refresh data now', icon: 'refresh', onSelect: h.refresh },
    { id: 'act:help', group: 'Actions', label: 'Keyboard shortcuts', icon: 'keyboard', onSelect: h.showHelp },
    ...ranges.map((r) => ({
      id: `act:range:${r}`,
      group: 'Actions',
      label: `Time range: ${rangeLabel[r]}`,
      icon: 'clock' as const,
      onSelect: () => h.setRange(r),
    })),
  ]
  if (ctx.ai)
    actions.unshift({
      id: 'act:ask',
      group: 'Actions',
      label: 'Ask Mitoshi',
      detail: 'a',
      icon: 'spark',
      onSelect: h.askAssistant,
    })
  if (ctx.collapsible)
    actions.push({
      id: 'act:sidebar',
      group: 'Actions',
      label: 'Collapse or expand the sidebar',
      icon: 'sidebar',
      onSelect: h.toggleSidebar,
    })
  if (ctx.repo)
    actions.push({
      id: 'act:favourite',
      group: 'Actions',
      label: ctx.favourite ? `Remove ${ctx.repo} from favourites` : `Add ${ctx.repo} to favourites`,
      icon: 'star',
      onSelect: () => h.toggleFavourite(ctx.repo),
    })
  if (ctx.hasAnalysis)
    actions.push({
      id: 'act:copy',
      group: 'Actions',
      label: 'Copy analysis for AI',
      detail: 'This run',
      icon: 'copy',
      onSelect: h.copyAnalysis,
    })
  return ctx.reposOnly ? repos : [...pages, ...repos, ...actions]
}

const isRepo = (i: PaletteItem): boolean => i.id.startsWith('repo:')

/** Keeps every slot a repository held, but puts the favourites in the first ones. */
const favouritesFirst = (ranked: PaletteItem[]): PaletteItem[] => {
  const repos = ranked.filter(isRepo)
  const sorted = [
    ...repos.filter((i) => i.group === FAVOURITES),
    ...repos.filter((i) => i.group !== FAVOURITES),
  ]
  let at = 0
  return ranked.map((i) => (isRepo(i) ? (sorted[at++] ?? i) : i))
}

const runLabel = (run: RunSummary): string => (run.number ? `${run.workflow} #${run.number}` : run.workflow)

const runDetail = (run: RunSummary): string =>
  [run.repo, run.title, run.branch, run.actor].filter(Boolean).join(' · ')

const openRun = (run: RunSummary, h: PaletteHandlers) => () =>
  h.go(href({ name: 'run', repo: run.repo, id: run.id, attempt: run.attempt }))

const runScore = (query: string, run: RunSummary): number | null => {
  const score = rank(query, runLabel(run), runDetail(run))
  if (score === null) return null
  const exact = run.number
    ? query
        .toLowerCase()
        .split(/\s+/)
        .some((t) => t === `#${run.number}`)
    : false
  return exact ? score - EXACT_NUMBER_BONUS : score
}

const runItem = (run: RunSummary, h: PaletteHandlers): PaletteItem => ({
  id: `run:${run.repo}:${run.id}:${run.attempt}`,
  group: 'Runs',
  label: runLabel(run),
  detail: runDetail(run),
  icon: 'workflow',
  mark: <StatusIcon status={run.status} conclusion={run.conclusion} />,
  onSelect: openRun(run, h),
})

const linkTitle = (route: Route, runs: readonly RunSummary[]): string => {
  switch (route.name) {
    case 'run': {
      const known = runs.find((r) => r.repo === route.repo && r.id === route.id)
      const name = known ? runName(known) : `run ${runIdLabel(route.id)}`
      return route.job ? `${route.repo} ${name} job ${route.job}` : `${route.repo} ${name}`
    }
    case 'pr':
      return `${route.repo} pull request #${route.number}`
    case 'repo':
      return route.tab === 'runs' ? `${route.repo} runs` : route.repo
    default:
      return ''
  }
}

const linkItem = (route: Route, runs: readonly RunSummary[], h: PaletteHandlers): PaletteItem => ({
  id: 'link:open',
  group: 'Open',
  label: 'Open in Mitoshi',
  detail: linkTitle(route, runs),
  icon: 'link',
  onSelect: () => h.go(href(route)),
})

const isShortNumber = (n: number): boolean => String(n).length < RUN_ID_DIGITS

export const searchItems = (
  items: PaletteItem[],
  query: string,
  ctx: PaletteContext,
  h: PaletteHandlers,
): PaletteItem[] => {
  const q = query.trim()
  const limit = q === '' || ctx.reposOnly ? LIMIT : MATCH_LIMIT
  const link = githubRoute(q)
  if (link !== null) return [linkItem(link, ctx.runs, h)]
  const n = numericTarget(q)
  const matching = q === '' || ctx.reposOnly ? [] : ctx.runs
  const scored = matching.flatMap((run) => {
    const score = runScore(q, run)
    return score === null ? [] : [{ run, score }]
  })
  const byNumber =
    n !== null && isShortNumber(n)
      ? scored
          .filter((s) => s.run.number === n)
          .toSorted((a, b) => Number(b.run.repo === ctx.repo) - Number(a.run.repo === ctx.repo))
          .map((s) => s.run)
      : []
  const listed = new Set(byNumber)
  const runs = scored
    .filter((s) => !listed.has(s.run))
    .toSorted((a, b) => a.score - b.score)
    .slice(0, RUN_LIMIT)
  const ranked = [
    ...items.flatMap((item) => {
      const score = rank(q, item.label, item.detail)
      return score === null ? [] : [{ item, score }]
    }),
    ...runs.map((s) => ({ item: runItem(s.run, h), score: s.score })),
  ]
    .toSorted((a, b) => a.score - b.score)
    .map((r) => r.item)
  const ordered = favouritesFirst(ranked)
  const matches: PaletteItem[] = byNumber.map((run) => ({
    id: `jump:run:${run.repo}:${run.id}:${run.attempt}`,
    group: 'Jump to',
    label: `Run #${run.number} · ${run.workflow}`,
    detail: runDetail(run),
    icon: 'workflow',
    mark: <StatusIcon status={run.status} conclusion={run.conclusion} />,
    onSelect: openRun(run, h),
  }))
  if (n === null || !ctx.repo) return [...matches, ...ordered].slice(0, limit)
  const byId: PaletteItem = {
    id: `jump:run:${n}`,
    group: 'Jump to',
    label: `Run id ${n}`,
    detail: ctx.repo,
    icon: 'workflow',
    onSelect: () => h.go(href({ name: 'run', repo: ctx.repo, id: n, attempt: 0 })),
  }
  const pr: PaletteItem = {
    id: `jump:pr:${n}`,
    group: 'Jump to',
    label: `Pull request #${n}`,
    detail: ctx.repo,
    icon: 'pr',
    onSelect: () => h.go(href({ name: 'pr', repo: ctx.repo, number: n })),
  }
  const jump = isShortNumber(n) ? [pr] : [byId]
  return [...matches, ...jump, ...ordered].slice(0, limit)
}
