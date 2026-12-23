import { api } from '../../api/api'
import type { AppDispatch } from '../../app/store'
import { readAs } from '../../lib/reads'
import { readCaps } from '../actions/api'
import { isLocalRepo } from '../fleet/derive'
import { prsApi } from '../prs/api'
import type { Known } from './known'

/** From how many repositories the search reads what no page has read yet. */
const REPOS = 5

const once = { subscribe: false } as const

/** The repositories whose runs and pull requests are worth reading ahead: the one at hand, the favourites, then the first of the list. */
export const nearest = (repo: string, favourites: readonly string[], repos: readonly string[]): string[] =>
  [...new Set([repo, ...favourites, ...repos].filter((r) => r && !isLocalRepo(r)))].slice(0, REPOS)

/** Reads what the search lists and nobody has read yet, from what the server holds, so that it costs no request to GitHub it can spare. True when something came. */
export const readMissing = async (
  dispatch: AppDispatch,
  { runs, prs, caps }: Known,
  repos: readonly string[],
): Promise<boolean> => {
  const withRuns = new Set(runs.map((run) => run.repo))
  const withPrs = new Set(prs.map((pr) => pr.repo))
  const withoutPrs = repos.filter((repo) => !withPrs.has(repo))
  const [first] = repos
  const reads = readAs('held', (): Promise<unknown>[] => [
    ...repos
      .filter((repo) => !withRuns.has(repo))
      .map((repo) => dispatch(api.endpoints.runs.initiate({ repo }, once)).unwrap()),
    ...(withoutPrs.length === 0
      ? []
      : [dispatch(prsApi.endpoints.openPrs.initiate({ repos: withoutPrs }, once)).unwrap()]),
    ...(first === undefined || caps.has(first) ? [] : [dispatch(readCaps(first))]),
  ])
  const answers = await Promise.allSettled(reads)
  return answers.some((a) => a.status === 'fulfilled')
}
