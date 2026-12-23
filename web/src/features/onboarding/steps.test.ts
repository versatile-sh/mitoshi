import { describe, expect, it } from 'vite-plus/test'
import type { GithubStatus } from './read'
import { deriveSteps, firstOpen, progressOf, type SetupFacts } from './steps'

const connected: GithubStatus = {
  source: 'GH_TOKEN',
  connected: true,
  scopes: null,
  rate: null,
  noLimit: false,
  problem: '',
  tokenPage: '',
}

const base = (over: Partial<SetupFacts> = {}): SetupFacts => ({
  mode: 'local',
  github: { kind: 'ready', status: connected },
  signedIn: false,
  followed: [],
  sampled: { kind: 'no-runs' },
  localRepos: [],
  confirmed: [],
  ...over,
})

const done = (facts: SetupFacts): string[] =>
  deriveSteps(facts)
    .filter((s) => s.done)
    .map((s) => s.id)

describe('deriveSteps', () => {
  it('lists the five local steps in order', () => {
    expect(deriveSteps(base()).map((s) => s.id)).toEqual(['github', 'follow', 'sampler', 'local', 'ai'])
  })

  it('drops the local run step on a team server', () => {
    expect(deriveSteps(base({ mode: 'server' })).map((s) => s.id)).toEqual([
      'github',
      'follow',
      'sampler',
      'ai',
    ])
  })

  it('marks GitHub done only when the probe succeeded', () => {
    expect(done(base())).toEqual(['github'])
    const broken: GithubStatus = { ...connected, connected: false, problem: 'bad_credentials' }
    expect(done(base({ github: { kind: 'ready', status: broken } }))).toEqual([])
  })

  it('explains a missing token and a rejected one differently', () => {
    const none: GithubStatus = { ...connected, source: 'none', connected: false }
    const bad: GithubStatus = { ...connected, connected: false, problem: 'bad_credentials' }
    expect(deriveSteps(base({ github: { kind: 'ready', status: none } }))[0]?.detail).toBe(
      'Not signed in yet',
    )
    expect(deriveSteps(base({ github: { kind: 'ready', status: bad } }))[0]?.detail).toBe(
      'GitHub refused the token',
    )
  })

  it('uses the session on a team server', () => {
    expect(done(base({ mode: 'server', signedIn: true }))).toContain('github')
    expect(done(base({ mode: 'server', signedIn: false }))).not.toContain('github')
  })

  it('detects following, sampling and local runs from the API facts', () => {
    const facts = base({
      followed: ['o/a', 'o/b'],
      sampled: { kind: 'sampled', repo: 'o/a' },
      localRepos: ['local/x'],
    })
    expect(done(facts)).toEqual(['github', 'follow', 'sampler', 'local'])
    expect(deriveSteps(facts)[1]?.detail).toBe('2 repositories followed')
  })

  it('never reports demo data as done work', () => {
    const facts = base({
      mode: 'demo',
      github: { kind: 'skipped' },
      followed: ['versatile-sh/vtc'],
      sampled: { kind: 'sampled', repo: 'versatile-sh/vtc' },
    })
    expect(done(facts)).toEqual([])
  })

  it('treats the AI step as manual until confirmed', () => {
    expect(deriveSteps(base())[4]).toMatchObject({ id: 'ai', manual: true, done: false })
    expect(done(base({ confirmed: ['ai'] }))).toContain('ai')
  })
})

describe('progress', () => {
  it('counts done steps and finds the first one still open', () => {
    const steps = deriveSteps(base({ followed: ['o/a'] }))
    expect(progressOf(steps)).toEqual({ done: 2, total: 5 })
    expect(firstOpen(steps)).toBe('sampler')
  })

  it('has no open step when everything is done', () => {
    const steps = deriveSteps(
      base({
        followed: ['o/a'],
        sampled: { kind: 'sampled', repo: 'o/a' },
        localRepos: ['local/x'],
        confirmed: ['ai'],
      }),
    )
    expect(firstOpen(steps)).toBeNull()
  })
})
