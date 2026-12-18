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

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

const problemText: Record<string, string> = {
  bad_credentials: 'GitHub rejected the token',
  rate_limited: 'GitHub rate limit used up',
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
    return { ...base, title, done: false, detail: 'Demo data: no GitHub connection yet' }
  if (f.github.kind === 'loading') return { ...base, title, done: false, detail: 'Checking the token' }
  if (f.github.kind === 'unknown')
    return { ...base, title, done: false, detail: 'This server does not report its token' }
  const s = f.github.status
  if (s.connected) return { ...base, title, done: true, detail: `Token from ${sourceLabel(s.source)}` }
  if (s.source === 'none') return { ...base, title, done: false, detail: 'No token found' }
  return { ...base, title, done: false, detail: problemText[s.problem] ?? 'The token does not work' }
}

const followStep = (f: SetupFacts): Step => ({
  id: 'follow',
  title: 'Follow repositories',
  manual: false,
  done: f.mode !== 'demo' && f.followed.length > 0,
  detail:
    f.mode === 'demo'
      ? 'Demo data: one sample repository'
      : f.followed.length > 0
        ? `${plural(f.followed.length, 'repository', 'repositories')} followed`
        : 'None followed yet',
})

const samplerDetail = (f: SetupFacts): string => {
  if (f.mode === 'demo') return 'Demo data'
  const s = f.sampled
  if (s.kind === 'no-runs') return f.followed.length > 0 ? 'No run to check yet' : 'Follow a repository first'
  if (s.kind === 'loading') return `Checking the latest run of ${s.repo}`
  if (s.kind === 'sampled') return `Samples found on the latest run of ${s.repo}`
  return `The latest run of ${s.repo} has no samples`
}

const samplerStep = (f: SetupFacts): Step => ({
  id: 'sampler',
  title: 'Add the sampler to a workflow',
  manual: false,
  done: f.mode !== 'demo' && f.sampled.kind === 'sampled',
  detail: samplerDetail(f),
})

const localStep = (f: SetupFacts): Step => ({
  id: 'local',
  title: 'Try a local run',
  manual: false,
  done: f.localRepos.length > 0,
  detail:
    f.localRepos.length > 0
      ? `${plural(f.localRepos.length, 'local repository', 'local repositories')} recorded`
      : 'No local run recorded',
})

const aiStep = (f: SetupFacts): Step => {
  const done = f.confirmed.includes('ai')
  return {
    id: 'ai',
    title: 'Connect your AI',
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
