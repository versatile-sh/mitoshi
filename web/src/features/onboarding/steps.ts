import { plural } from '../../lib/format'
import type { AppConfig } from '../../model/types'
import { sourceLabel, type GithubStatus } from './read'

export type StepId = 'github' | 'follow' | 'sampler' | 'local' | 'ai'

export type GithubFacts =
  | { kind: 'skipped' }
  | { kind: 'loading' }
  | { kind: 'unknown' }
  | { kind: 'ready'; status: GithubStatus }

export type SampledFacts =
  | { kind: 'no-runs' }
  | { kind: 'loading'; repo: string }
  | { kind: 'sampled'; repo: string }
  | { kind: 'unsampled'; repo: string }

export type SetupFacts = {
  mode: AppConfig['mode']
  github: GithubFacts
  signedIn: boolean
  followed: string[]
  sampled: SampledFacts
  localRepos: string[]
  confirmed: string[]
}

export type Step = { id: StepId; title: string; detail: string; done: boolean; manual: boolean }

const problemText: Record<string, string> = {
  bad_credentials: 'GitHub refused the token',
  rate_limited: 'The requests of this hour are used up',
  unreachable: 'GitHub could not be reached',
}

const githubStep = (f: SetupFacts): Step => {
  const base = { id: 'github' as const, manual: false }
  if (f.mode === 'server')
    return {
      ...base,
      title: 'Sign in and link GitHub',
      done: f.signedIn,
      detail: f.signedIn ? 'Signed in with GitHub linked' : 'Not signed in, or GitHub is not linked',
    }
  const title = 'Connect GitHub'
  if (f.github.kind === 'skipped')
    return { ...base, title, done: false, detail: 'Sample data, nobody is signed in' }
  if (f.github.kind === 'loading') return { ...base, title, done: false, detail: 'Checking the token' }
  if (f.github.kind === 'unknown')
    return { ...base, title, done: false, detail: 'This server does not say where its token is from' }
  const s = f.github.status
  if (s.connected) return { ...base, title, done: true, detail: `Token from ${sourceLabel(s.source)}` }
  if (s.source === 'none') return { ...base, title, done: false, detail: 'Not signed in yet' }
  return { ...base, title, done: false, detail: problemText[s.problem] ?? 'The token does not work' }
}

const followStep = (f: SetupFacts): Step => ({
  id: 'follow',
  title: 'Choose repositories',
  manual: false,
  done: f.mode !== 'demo' && f.followed.length > 0,
  detail:
    f.mode === 'demo'
      ? `Sample data: ${plural(f.followed.length, 'sample repository', 'sample repositories')}`
      : f.followed.length > 0
        ? `${plural(f.followed.length, 'repository', 'repositories')} followed`
        : 'None yet',
})

const samplerDetail = (f: SetupFacts): string => {
  if (f.mode === 'demo') return 'Sample data'
  const s = f.sampled
  if (s.kind === 'no-runs')
    return f.followed.length > 0 ? 'No run to look at yet' : 'Choose a repository first'
  if (s.kind === 'loading') return `Looking at the latest run of ${s.repo}`
  if (s.kind === 'sampled') return `The latest run of ${s.repo} was measured`
  return `The latest run of ${s.repo} was not measured`
}

const samplerStep = (f: SetupFacts): Step => ({
  id: 'sampler',
  title: 'Measure CPU, memory and disk',
  manual: false,
  done: f.mode !== 'demo' && f.sampled.kind === 'sampled',
  detail: samplerDetail(f),
})

const localStep = (f: SetupFacts): Step => ({
  id: 'local',
  title: 'Run something here',
  manual: false,
  done: f.localRepos.length > 0,
  detail:
    f.localRepos.length > 0
      ? `Runs of ${plural(f.localRepos.length, 'folder')} on this machine`
      : 'No run of this machine yet',
})

const aiStep = (f: SetupFacts): Step => {
  const done = f.confirmed.includes('ai')
  return {
    id: 'ai',
    title: 'Connect your coding agent',
    manual: true,
    done,
    detail: done ? 'Marked as done' : 'Mitoshi cannot see this one: tell it when you are done',
  }
}

/** The ordered checklist for a mode; each step knows whether the API already shows it done. */
export const deriveSteps = (f: SetupFacts): Step[] => [
  githubStep(f),
  followStep(f),
  samplerStep(f),
  ...(f.mode === 'server' ? [] : [localStep(f)]),
  aiStep(f),
]

export const progressOf = (steps: Step[]): { done: number; total: number } => ({
  done: steps.filter((s) => s.done).length,
  total: steps.length,
})

export const firstOpen = (steps: Step[]): StepId | null => steps.find((s) => !s.done)?.id ?? null
