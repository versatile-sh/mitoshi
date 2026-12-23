import { count, duration, pct, plural, relative } from '../../lib/format'
import { isFew } from '../../lib/rates'
import { nameOf } from '../../lib/repo'
import { csvOf, type CsvColumn } from '../fleet/csv'
import { rateTone } from '../fleet/derive'
import type { Health, RepoCardData } from '../overview/types'
import { changeOf, isSlower, ratesIn } from './history'
import { shortName } from './longName'
import { healthText, noRuns } from './RepoHealth'
import { parseRepoSort, sortParam, sortRepos, type RepoSort } from './sort'

/** The filters of the page, kept in its address. A repository is listed when it has one of the states picked, or gets slower and that is picked; nothing picked means every one. */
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
        ((f.health.length === 0 && !f.slower) ||
          f.health.includes(c.health) ||
          (f.slower && isSlower(c.history))) &&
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

const told = (what: string, more = ''): Reason => ({ who: '', what, where: '', more })

const BRANCH = 14

const brief = (branch: string): string =>
  branch.length > BRANCH ? `${branch.slice(0, BRANCH - 1)}…` : branch

export type Reason = { who: string; what: string; where: string; more: string }

/** Why a repository has the health it has: the workflow that broke, whose name a narrow column may cut, what happened and on which branch, and what only a wide column has room for. */
export const reasonParts = (card: RepoCardData, now: number): Reason => {
  const r = card.reason
  if (card.health === 'unknown') return told(quiet(card))
  if (!r) return told(healthText[card.health].tip)
  const on = r.branch ? ` on ${brief(r.branch)}` : ''
  switch (r.rule) {
    case 'red':
      return {
        who: r.workflow ?? 'A workflow',
        what: `broke ${r.since ? relative(r.since, now) : 'and is still red'}`,
        where: on,
        more: [
          r.runs > 1 ? `, ${r.runs} red runs` : '',
          r.more ? `, ${plural(r.more, 'more workflow')} red` : '',
        ].join(''),
      }
    case 'failed_24h':
      return told(`${plural(r.runs, 'run')}${on} failed`, ' in the last 24 h')
    case 'success_rate':
      return told(`${r.runs} of ${plural(r.of ?? r.runs, 'run')}${on} failed`, ' in 7 days')
    default:
      return told(
        r.runs === 1
          ? `The last run${on} passed`
          : r.runs === r.of
            ? `${r.runs === 2 ? 'Both' : `All ${r.runs}`} runs${on} passed`
            : `The last ${r.runs} runs${on} passed`,
      )
  }
}

/** Why a repository has the health it has, in words. */
export const reasonText = (card: RepoCardData, now: number): string => {
  const { who, what, where, more } = reasonParts(card, now)
  return `${who} ${what}${where}${more}`.trim()
}

/** Which runs the health was judged by, for the reader who wonders why a red run does not count. */
export const judgedOn = (card: RepoCardData): string =>
  !card.reason
    ? healthText[card.health].tip
    : card.reason.branch
      ? `Health looks at the runs of ${card.reason.branch}. Other branches and pull requests do not count.`
      : 'Judged by the runs of every branch, because none of the default branch is in the range.'

/** Which runs of a repository do not count in its figures, for the line that says of how many they are. */
export const COUNTED =
  'They passed or failed. The others were cancelled or skipped, have not finished, or are older and were not read.'

/** The runs that the figures of a repository are made of, those that passed or failed, and of how many when the range had more. */
export const countedRuns = (
  card: RepoCardData,
): { runs: string; ofAll: string; unit: string; tip: string } => {
  const { of } = ratesIn(card.history)
  const all = Math.max(of, card.runs ?? 0)
  if (card.unread) return { runs: '–', ofAll: '', unit: '', tip: '' }
  return {
    runs: count(of),
    ofAll: all > of ? `of ${count(all)}` : '',
    unit: all === 1 ? 'run' : 'runs',
    tip: `${count(of)} of ${plural(all, 'run')} count here`,
  }
}

const SURE_PCT = 99

/** How many of these runs passed: a share, which is whole only when none failed, or the count while they are few. */
export const passedShare = (card: RepoCardData): { text: string; tone: string } => {
  const rates = ratesIn(card.history)
  if (rates.of === 0) return { text: '–', tone: 'muted' }
  if (isFew(rates)) return { text: `${rates.passed} of ${rates.of}`, tone: '' }
  const share = rates.passedPct ?? 0
  return { text: pct(rates.failed > 0 ? Math.min(SURE_PCT, share) : share), tone: rateTone(share) }
}

const LINE = 34

/** The first names of a list and how many are left: "web-shop, vtc and 3 more"; the first one alone when two are too long for the line under a figure. */
export const someNames = (cards: readonly RepoCardData[]): { names: string[]; rest: number } => {
  const names = cards.slice(0, 2).map((c) => shortName(nameOf(c.repo)))
  const left = cards.length > 2 ? ` and ${cards.length - 2} more` : ''
  const shown = `${names.join(', ')}${left}`.length > LINE ? names.slice(0, 1) : names
  return { names: shown, rest: cards.length - shown.length }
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
  ['success_pct', (c) => ratesIn(c.history).passedPct],
  ['default_branch_success_7d_pct', (c) => c.success_rate_7d],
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
