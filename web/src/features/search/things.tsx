import { href, runHref } from '../../app/route'
import { ownerOf, shortRepo } from '../../lib/repo'
import { runName, runWorkflowLine } from '../../lib/runName'
import type { RunView } from '../../model/types'
import { Icon, StatusIcon } from '../../ui'
import { jobHref } from '../context/addresses'
import type { PrSummary } from '../prs/types'
import { entryOf, FAVOURITE, HERE, line, type Entry } from './entry'
import type { KnownRun } from './known'

const RepoMark = ({ health = 'unknown', starred }: { health?: string | undefined; starred: boolean }) => (
  <span className="search-repo">
    <Icon name={starred ? 'star' : 'repo'} />
    <span className={`health-dot is-${health}`} aria-hidden />
  </span>
)

/** A repository, found by its name and by its whole name with the owner; a favourite has a star for its icon. */
export const repoEntry = (repo: string, org: string, health: string | undefined, near: number): Entry => {
  const label = shortRepo(repo, org)
  const starred = near >= FAVOURITE
  return entryOf(
    {
      id: `repo:${repo}`,
      label,
      ...(label === repo ? {} : { detail: ownerOf(repo) }),
      icon: 'repo',
      mark: <RepoMark health={health} starred={starred} />,
      kind: 'Repository',
      to: href({ name: 'repo', repo, tab: 'overview' }),
      names: [repo],
    },
    near,
  )
}

/** A run by the name GitHub gives it, then its workflow and number, its repository and its branch. */
export const runEntry = (run: KnownRun, org: string, near: number): Entry => {
  const numbered = runWorkflowLine(run)
  return entryOf(
    {
      id: `run:${run.repo}#${run.id}`,
      label: runName(run),
      detail: line(numbered, shortRepo(run.repo, org), run.branch),
      own: numbered?.length,
      icon: 'workflow',
      mark: <StatusIcon status={run.status} conclusion={run.conclusion} />,
      kind: 'Run',
      to: runHref(run),
      fact: run.actor,
    },
    near,
  )
}

/** A pull request by its title, then its number, its repository and its branch. */
export const prEntry = (pr: PrSummary, org: string, near: number): Entry => {
  const number = `#${pr.number}`
  return entryOf(
    {
      id: `pr:${pr.repo}${number}`,
      label: pr.title,
      detail: line(number, shortRepo(pr.repo, org), pr.branch),
      own: number.length,
      icon: pr.state === 'merged' ? 'merge' : 'pr',
      kind: 'Pull request',
      to: href({ name: 'pr', repo: pr.repo, number: pr.number }),
      fact: line(pr.author, pr.state),
    },
    near,
  )
}

/** The workflows of the runs that were read, each once. */
export const workflowEntries = (
  runs: readonly KnownRun[],
  org: string,
  nearOf: (repo: string) => number,
): Entry[] => {
  const seen = new Map<string, Entry>()
  for (const { repo, workflow, workflow_path: path } of runs) {
    const id = `workflow:${repo}:${workflow}`
    if (workflow === '' || seen.has(id)) continue
    const to = href({ name: 'repo', repo, tab: 'workflows', workflow: path ?? workflow })
    const detail = shortRepo(repo, org)
    seen.set(
      id,
      entryOf({ id, label: workflow, detail, icon: 'workflow', kind: 'Workflow', to }, nearOf(repo)),
    )
  }
  return [...seen.values()]
}

/** The files that the pull request on screen changes, each found by its name and by its whole path. */
export const fileEntries = (
  { repo, number }: { repo: string; number: number },
  files: readonly string[] = [],
): Entry[] =>
  files.map((file) => {
    const name = file.lastIndexOf('/') + 1
    return entryOf(
      {
        id: `file:${repo}#${number}:${file}`,
        label: file.slice(name),
        ...(name === 0 ? {} : { detail: file.slice(0, name - 1) }),
        icon: 'file',
        kind: 'Changed file',
        to: href({ name: 'pr', repo, number, tab: 'files', file }),
        names: [file],
      },
      HERE,
    )
  })

/** The jobs of a run whose page was read. */
export const jobEntries = ({ run, jobs }: RunView, org: string, near: number): Entry[] =>
  (jobs ?? []).map((job) =>
    entryOf(
      {
        id: `job:${run.repo}#${run.id}:${job.id}`,
        label: job.name,
        detail: line(runWorkflowLine(run) ?? runName(run), shortRepo(run.repo, org)),
        icon: 'list',
        mark: <StatusIcon status={job.status} conclusion={job.conclusion} />,
        kind: 'Job',
        to: jobHref(run, job.id),
      },
      near,
    ),
  )
