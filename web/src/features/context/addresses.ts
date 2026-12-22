import { runHref, type RepoTab } from '../../app/route'
import { repoWeb } from '../../lib/githubWeb'
import { safeHref } from '../../lib/safeHref'
import { workflowFile } from '../actions/derive'
import { isLocalRepo } from '../fleet/derive'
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

/** Where the log of a job, of one of its steps or of one line of it opens in the app. */
export const logHref = (run: RunKey, job: number, at: { step?: number | null; line?: number } = {}): string =>
  runHref(run, {
    tab: 'jobs',
    job,
    ...(at.step ? { step: at.step } : {}),
    ...(at.line ? { line: at.line } : {}),
    pane: 'logs',
  })
