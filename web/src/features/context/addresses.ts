import { href, type RepoTab } from '../../app/route'
import { repoWeb } from '../../lib/githubWeb'
import { safeHref } from '../../lib/safeHref'
import { sha256 } from '../../lib/sha256'
import { workflowFile } from '../actions/derive'
import { isLocalRepo } from '../fleet/derive'
import { withPane, type RunRoute } from '../run/tabs'
import type { RunKey, Thing } from './target'

/** Any run of a repository: its address names the GitHub the repository is on. */
export type Origin = { url?: string | undefined; provider?: string | undefined }

/** The repository a thing belongs to, empty for a page of the app. */
export const repoOfThing = (thing: Thing): string =>
  'repo' in thing ? thing.repo : 'run' in thing ? thing.run.repo : ''

const attemptPage = ({ attempt }: RunKey): string => (attempt > 0 ? `/attempts/${attempt}` : '')

const repoPage = (tab: RepoTab): string => (tab === 'overview' ? '' : tab === 'prs' ? '/pulls' : '/actions')

/** The page GitHub has for a thing, null when it has none. */
export const githubOf = (thing: Thing, { url, provider = 'github' }: Origin = {}): string | null => {
  const repo = repoOfThing(thing)
  if (repo === '' || isLocalRepo(repo) || provider !== 'github') return null
  const web = repoWeb({ repo, url: safeHref(url) })
  switch (thing.kind) {
    case 'run':
      return `${web}/actions/runs/${thing.run.id}${attemptPage(thing.run)}`
    case 'job':
      return `${web}/actions/runs/${thing.run.id}/job/${thing.job}`
    case 'step':
    case 'line':
      return `${web}/actions/runs/${thing.run.id}/job/${thing.job}${thing.step ? `#step:${thing.step}:1` : ''}`
    case 'pr':
      return `${web}/pull/${thing.number}`
    case 'file':
      return `${web}/pull/${thing.number}/files#diff-${sha256(thing.file)}`
    case 'workflow': {
      const file = workflowFile(thing.workflow)
      return file && `${web}/actions/workflows/${file}`
    }
    case 'repo':
      return `${web}${repoPage(thing.tab)}`
    default:
      return null
  }
}

type Place = { step?: number | null; line?: number }

const pageOf = (run: RunKey, screen: RunRoute | null): RunRoute => screen ?? { name: 'run', ...run }

/** Where a job opens: in the panel of the page on screen when that shows its run, else in the list of its jobs. */
export const jobHref = (run: RunKey, job: number, screen: RunRoute | null = null): string =>
  href(withPane(pageOf(run, screen), job, 'steps'))

/** Where the log of a job, of one of its steps or of one line of it opens, in the same panel as the job. */
export const logHref = (
  run: RunKey,
  job: number,
  { step, line }: Place = {},
  screen: RunRoute | null = null,
): string =>
  href(withPane(pageOf(run, screen), job, 'logs', { ...(step ? { step } : {}), ...(line ? { line } : {}) }))
