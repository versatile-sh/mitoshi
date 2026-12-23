import type { RunSummary } from '../../../model/types'
import type { StatTone } from '../../../ui'
import type { RepoCardData } from '../../overview/types'
import type { CheckRollup } from '../../prs/types'

type Asked = Pick<RepoCardData, 'repo' | 'open_prs'> & { last_run?: Pick<RunSummary, 'created_at'> }

const ranAt = (r: Asked): number => (r.last_run ? Date.parse(r.last_run.created_at) || 0 : 0)

/** The repositories with open pull requests whose lists are worth a request: the ones that ran last. */
export const busiestWithPrs = (cards: readonly Asked[], most: number): string[] =>
  cards
    .filter((r) => r.open_prs > 0)
    .toSorted((a, b) => ranAt(b) - ranAt(a) || a.repo.localeCompare(b.repo))
    .slice(0, most)
    .map((r) => r.repo)

/** The checks of a pull request in a few words, what stops a merge before what is still going. */
export const checksOf = (c: CheckRollup): { text: string; tone: StatTone } => {
  if (c.total === 0) return { text: 'No checks', tone: 'neutral' }
  const required = c.required_failing.length
  if (required > 0) return { text: `${required} required failing`, tone: 'danger' }
  if (c.failure > 0) return { text: `${c.failure} failing`, tone: 'danger' }
  const going = c.running + c.queued
  if (going > 0) return { text: `${going} to go`, tone: 'warn' }
  return { text: 'All passed', tone: 'ok' }
}
