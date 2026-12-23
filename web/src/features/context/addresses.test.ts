import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, runHref } from '../../app/route'
import type { RunRoute } from '../run/tabs'
import { githubOf, jobHref, logHref, repoOfThing } from './addresses'
import { thingAt, type Thing } from './target'

const run = { repo: 'acme/web', id: 42, attempt: 1 }

const at = (address: string): Thing => {
  const thing = thingAt(address)
  if (!thing) throw new Error(`nothing at ${address}`)
  return thing
}

const tab = (name: 'overview' | 'prs' | 'runs'): string | null =>
  githubOf(at(href({ name: 'repo', repo: 'acme/web', tab: name })))

const workflow = (name: string): string | null =>
  githubOf(at(href({ name: 'repo', repo: 'acme/web', tab: 'workflows', workflow: name })))

describe('githubOf', () => {
  it('opens a run on the attempt that was pointed at', () => {
    expect(githubOf(at(runHref(run)))).toBe('https://github.com/acme/web/actions/runs/42/attempts/1')
  })

  it('opens the newest attempt when the address names none', () => {
    expect(githubOf(at(runHref({ ...run, attempt: 0 })))).toBe('https://github.com/acme/web/actions/runs/42')
  })

  it('opens a job', () => {
    expect(githubOf(at(runHref(run, { tab: 'jobs', job: 7 })))).toBe(
      'https://github.com/acme/web/actions/runs/42/job/7',
    )
  })

  it('opens a job at the step', () => {
    expect(githubOf(at(logHref(run, 7, { step: 3 })))).toBe(
      'https://github.com/acme/web/actions/runs/42/job/7#step:3:1',
    )
  })

  it('opens the step that holds a line', () => {
    expect(githubOf(at(logHref(run, 7, { step: 3, line: 120 })))).toBe(
      'https://github.com/acme/web/actions/runs/42/job/7#step:3:1',
    )
  })

  it('opens the job for a line of no step', () => {
    expect(githubOf(at(logHref(run, 7, { line: 120 })))).toBe(
      'https://github.com/acme/web/actions/runs/42/job/7',
    )
  })

  it('opens a pull request', () => {
    expect(githubOf(at(href({ name: 'pr', repo: 'acme/web', number: 9 })))).toBe(
      'https://github.com/acme/web/pull/9',
    )
  })

  it('opens the page of a repository that matches the tab', () => {
    expect(tab('overview')).toBe('https://github.com/acme/web')
    expect(tab('prs')).toBe('https://github.com/acme/web/pulls')
    expect(tab('runs')).toBe('https://github.com/acme/web/actions')
  })

  it('opens a workflow by its file', () => {
    expect(workflow('.github/workflows/ci.yml')).toBe('https://github.com/acme/web/actions/workflows/ci.yml')
    expect(workflow('Nightly build')).toBeNull()
  })

  it('stays on the server a run was read from', () => {
    const url = 'https://git.example.com/acme/web/actions/runs/42'
    expect(githubOf(at(runHref(run)), { url, provider: 'github' })).toBe(
      'https://git.example.com/acme/web/actions/runs/42/attempts/1',
    )
  })

  it('has no page for what was not read from GitHub', () => {
    expect(githubOf(at(runHref({ ...run, repo: 'local/web' })))).toBeNull()
    expect(githubOf(at(runHref(run)), { provider: 'local' })).toBeNull()
  })

  it('has no page for a test or for a page of the app', () => {
    expect(githubOf(at(href({ name: 'e2e', repo: 'acme/web', test: 'abc' })))).toBeNull()
    expect(githubOf(at(href({ name: 'runs' })))).toBeNull()
  })
})

describe('repoOfThing', () => {
  it('is the repository of the run, or of the thing itself', () => {
    expect(repoOfThing(at(runHref(run, { tab: 'jobs', job: 7 })))).toBe('acme/web')
    expect(repoOfThing(at(href({ name: 'pr', repo: 'acme/api', number: 9 })))).toBe('acme/api')
  })

  it('is empty for a page of the app', () => {
    expect(repoOfThing(at(href({ name: 'runs' })))).toBe('')
  })
})

describe('logHref', () => {
  it('leads to the job, the step or the line in the log of the job', () => {
    expect(at(logHref(run, 7))).toMatchObject({ kind: 'job', job: 7 })
    expect(at(logHref(run, 7, { step: 3 }))).toMatchObject({ kind: 'step', step: 3 })
    expect(at(logHref(run, 7, { step: null, line: 12 }))).toMatchObject({
      kind: 'line',
      step: null,
      line: 12,
    })
  })
})

const screen = (address: string): RunRoute | null => {
  const route = parseRoute(address)
  return route.name === 'run' ? route : null
}

describe('a job and its log in the page that is open', () => {
  const canvas = screen(runHref({ ...run, attempt: 0 }, { tab: 'canvas', job: 6 }))
  const list = screen(runHref(run, { tab: 'jobs', job: 6, open: ['test'] }))
  const summary = screen(runHref(run))

  it('open beside the canvas they were found on, at the attempt it shows', () => {
    const latest = { ...run, attempt: 0 }
    expect(jobHref(run, 7, canvas)).toBe(runHref(latest, { tab: 'canvas', job: 7 }))
    expect(logHref(run, 7, { step: 3 }, canvas)).toBe(
      runHref(latest, { tab: 'canvas', job: 7, step: 3, pane: 'logs' }),
    )
  })

  it('keep the groups of the list open', () => {
    expect(jobHref(run, 7, list)).toBe(runHref(run, { tab: 'jobs', job: 7, open: ['test'] }))
  })

  it('open in the list of jobs from any other place', () => {
    expect(jobHref(run, 7)).toBe(runHref(run, { tab: 'jobs', job: 7 }))
    expect(jobHref(run, 7, summary)).toBe(runHref(run, { tab: 'jobs', job: 7 }))
  })
})
