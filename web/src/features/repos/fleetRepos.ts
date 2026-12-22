import { duration, plural, relative } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { csvOf, type CsvColumn } from '../fleet/csv'
import type { Health, RepoCardData } from '../overview/types'
import { changeOf, isSlower } from './history'
import { healthText, noRuns } from './RepoHealth'
import { parseRepoSort, sortParam, sortRepos, type RepoSort } from './sort'

/** The filters of the page, kept in its address; no health picked means every one. */
export type RepoFilter = { health: Health[]; slower: boolean; search: string; sort: RepoSort }

export const WORST_FIRST: RepoSort = { key: 'health', dir: 'desc' }

export const noRepoFilter = { health: [], slower: false, search: '' } satisfies Partial<RepoFilter>

/** The states of a repository, the worst first. */
export const healths = ['failing', 'warn', 'ok', 'unknown'] as const satisfies readonly Health[]

export const readRepoFilter = (q: URLSearchParams): RepoFilter => ({
  health: healths.filter((h) => (q.get('health') ?? '').split(',').includes(h)),
  slower: q.get('slower') === '1',
  search: q.get('q') ?? '',
  sort: parseRepoSort(q.get('sort'), WORST_FIRST),
})

export const writeRepoFilter = (q: URLSearchParams, next: Partial<RepoFilter>): void => {
  const all = { ...readRepoFilter(q), ...next }
  const put = (name: string, value: string): void => {
    if (value) q.set(name, value)
    else q.delete(name)
  }
  put('health', healths.filter((h) => all.health.includes(h)).join(','))
  put('slower', all.slower ? '1' : '')
  put('q', all.search)
  const sort = sortParam(all.sort)
  put('sort', sort === sortParam(WORST_FIRST) ? '' : sort)
}

export const isRepoFiltered = (f: RepoFilter): boolean =>
  f.health.length > 0 || f.slower || f.search.trim() !== ''

/** The repositories that pass the filters, in the order of the page. */
export const listedRepos = (cards: readonly RepoCardData[], f: RepoFilter): RepoCardData[] => {
  const text = f.search.trim().toLowerCase()
  return sortRepos(
    cards.filter(
      (c) =>
        (f.health.length === 0 || f.health.includes(c.health)) &&
        (!f.slower || isSlower(c.history)) &&
        (text === '' || c.repo.toLowerCase().includes(text)),
    ),
    f.sort,
  )
}

const quiet = (card: RepoCardData): string => {
  if (card.unread) return noRuns(card)
  if (!card.last_run) return 'No run in this range'
  return card.running + card.queued > 0 ? 'No run has finished yet' : 'No run passed or failed'
}

const told = (what: string) => ({ who: '', what })

/** Why a repository has the health it has, in two parts: the workflow that broke, whose name a narrow column may cut, and what happened. */
export const reasonParts = (card: RepoCardData, now: number): { who: string; what: string } => {
  const r = card.reason
  if (card.health === 'unknown') return told(quiet(card))
  if (!r) return told(healthText[card.health].tip)
  switch (r.rule) {
    case 'red':
      return {
        who: r.workflow ?? 'A workflow',
        what: [
          `broke ${r.since ? relative(r.since, now) : 'and is still red'}`,
          r.runs > 1 ? `, ${r.runs} red runs` : '',
          r.more ? `, ${plural(r.more, 'more workflow')} red` : '',
        ].join(''),
      }
    case 'failed_24h':
      return told(`${plural(r.runs, 'run')} failed in the last 24 h`)
    case 'success_rate':
      return told(`${r.runs} of ${plural(r.of ?? r.runs, 'run')} failed in 7 days`)
    default:
      return told(
        r.runs === 1
          ? 'The last run passed'
          : r.runs === r.of
            ? `All ${r.runs} runs passed`
            : `The last ${r.runs} runs passed`,
      )
  }
}

/** Why a repository has the health it has, in words. */
export const reasonText = (card: RepoCardData, now: number): string => {
  const { who, what } = reasonParts(card, now)
  return who ? `${who} ${what}` : what
}

/** Which runs the health was judged by, for the reader who wonders why a red run does not count. */
export const judgedOn = (card: RepoCardData): string =>
  !card.reason
    ? healthText[card.health].tip
    : card.reason.branch
      ? `Judged by the runs of ${card.reason.branch}. Pull requests do not count.`
      : 'Judged by the runs of every branch, because none of the default branch is in the range.'

/** The first names of a list and how many are left: "web-shop, vtc and 3 more". */
export const someNames = (cards: readonly RepoCardData[], most = 2): string => {
  const names = cards.slice(0, most).map((c) => nameOf(c.repo))
  const rest = cards.length - names.length
  return rest > 0 ? `${names.join(', ')} and ${rest} more` : names.join(' and ')
}

const columns: readonly CsvColumn<RepoCardData>[] = [
  ['repository', (c) => c.repo],
  ['health', (c) => healthText[c.health].label],
  ['rule', (c) => c.reason?.rule],
  ['branch', (c) => c.reason?.branch],
  ['workflow', (c) => c.reason?.workflow],
  ['broke_at', (c) => c.reason?.since],
  ['runs', (c) => (c.unread ? null : c.runs)],
  ['finished', (c) => c.history?.finished.reduce((n, x) => n + x, 0)],
  ['failed', (c) => c.history?.failed.reduce((n, x) => n + x, 0)],
  ['success_7d_pct', (c) => c.success_rate_7d],
  ['main_workflow', (c) => c.history?.main.workflow],
  ['median_s', (c) => c.history?.main.p50_s],
  ['median_before_s', (c) => c.history?.main.before_s],
  ['median_after_s', (c) => c.history?.main.after_s],
  ['open_pull_requests', (c) => (c.unread ? null : c.open_prs)],
  ['last_run_at', (c) => c.last_run?.created_at],
]

export const reposCsv = (cards: readonly RepoCardData[]): string => csvOf(columns, cards)

/** What the change of the main workflow reads like: "9m 51s, was 8m 28s". */
export const changeText = (card: RepoCardData): string | null => {
  const change = changeOf(card.history)
  return change ? `${duration(change.after)}, was ${duration(change.before)}` : null
}
