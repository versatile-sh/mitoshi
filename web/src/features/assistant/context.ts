import { repoOf, type Route } from '../../app/route'
import { runIdLabel } from '../../lib/runName'
import type { ChatContext } from './protocol'

export type ChipId = 'repo' | 'run' | 'job' | 'pr'

export type Chip = { id: ChipId; label: string }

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

export const chipsOf = (ctx: ChatContext | null): Chip[] => {
  if (ctx === null) return []
  const chips: Chip[] = [{ id: 'repo', label: ctx.repo }]
  if (ctx.run_id !== undefined)
    chips.push({
      id: 'run',
      label: ctx.attempt
        ? `Run ${runIdLabel(ctx.run_id)}, attempt ${ctx.attempt}`
        : `Run ${runIdLabel(ctx.run_id)}`,
    })
  if (ctx.job !== undefined) chips.push({ id: 'job', label: `Job ${ctx.job}` })
  if (ctx.pr !== undefined) chips.push({ id: 'pr', label: `Pull request #${ctx.pr}` })
  return chips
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
