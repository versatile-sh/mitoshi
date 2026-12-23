import { repoOf, type Route } from '../../app/route'
import { runIdLabel } from '../../lib/runName'
import type { ChatContext } from './protocol'

export type ChipId = 'repo' | 'run' | 'job' | 'pr'

export type Chip = { id: ChipId; label: string }

/** What the open page calls the run and the job, which a context knows by their ids only. */
export type Names = { run?: string | undefined; job?: string | undefined }

export type Candidate = {
  repo: string
  run: { id: number; attempt: number } | null
  job: number | null
  pr: number | null
}

/** What the open page offers as context: its repository, run, job and pull request, identifiers only. */
export const candidateOf = (route: Route, remembered: string): Candidate => ({
  repo: repoOf(route) || remembered,
  run: route.name === 'run' ? { id: route.id, attempt: route.attempt } : null,
  job: route.name === 'run' && route.job !== undefined ? route.job : null,
  pr: route.name === 'pr' ? route.number : null,
})

export const candidateKey = (c: Candidate): string =>
  [c.repo, c.run?.id ?? '', c.run?.attempt ?? '', c.job ?? '', c.pr ?? ''].join('|')

/** The context a new conversation sends: the candidate minus the chips the person removed. A removed repository needs another pick, and then nothing else of the old page applies. */
export const effectiveContext = (
  c: Candidate,
  removed: readonly ChipId[],
  picked: string,
): ChatContext | null => {
  const repoRemoved = removed.includes('repo')
  const repo = repoRemoved ? picked : c.repo
  if (repo === '') return null
  const same = !repoRemoved || picked === c.repo
  const run = same && !removed.includes('run') ? c.run : null
  const job = run !== null && !removed.includes('job') ? c.job : null
  const pr = same && !removed.includes('pr') ? c.pr : null
  return {
    repo,
    ...(run === null ? {} : { run_id: run.id, attempt: run.attempt }),
    ...(job === null ? {} : { job }),
    ...(pr === null ? {} : { pr }),
  }
}

const runLabel = (id: number, attempt: number, name: string | undefined): string => {
  const run = name ?? `Run ${runIdLabel(id)}`
  return attempt > 1 ? `${run}, attempt ${attempt}` : run
}

export const chipsOf = (ctx: ChatContext | null, names: Names = {}): Chip[] => {
  if (ctx === null) return []
  const chips: Chip[] = [{ id: 'repo', label: ctx.repo }]
  if (ctx.run_id !== undefined)
    chips.push({ id: 'run', label: runLabel(ctx.run_id, ctx.attempt ?? 1, names.run) })
  if (ctx.job !== undefined) chips.push({ id: 'job', label: names.job ?? `Job ${runIdLabel(ctx.job)}` })
  if (ctx.pr !== undefined) chips.push({ id: 'pr', label: `Pull request #${ctx.pr}` })
  return chips
}

const quoted = (kind: string, name: string | undefined, id: number): string =>
  name === undefined ? `${kind} ${runIdLabel(id)}` : `the ${kind} “${name}”`

/** What a conversation is about, as the end of a sentence; empty when it began with nothing. */
export const subjectOf = (ctx: ChatContext | null, names: Names = {}): string => {
  if (ctx === null) return ''
  const { repo, run_id: run, attempt = 1, job, pr } = ctx
  return [
    ...(job === undefined ? [] : [quoted('job', names.job, job)]),
    ...(run !== undefined && attempt > 1 ? [`attempt ${attempt}`] : []),
    ...(run === undefined ? [] : [quoted('run', names.run, run)]),
    ...(pr === undefined ? [] : [`pull request #${pr}`]),
    repo,
  ].join(' of ')
}

/** Starter questions that fit the context, so an empty panel is one click from an answer. */
export const startersOf = (ctx: ChatContext | null): string[] => {
  if (ctx === null) return []
  if (ctx.pr !== undefined)
    return ['Why are the checks of this pull request failing or slow?', 'Which check should I look at first?']
  if (ctx.run_id !== undefined)
    return [
      'Why is this run slow?',
      'What failed in this run, and how do I fix it?',
      'How does this run compare with the one before it?',
    ]
  return [
    'What are the slowest workflows lately?',
    'What do the findings of the last week say?',
    'Show me the duration trend of the latest runs.',
  ]
}
