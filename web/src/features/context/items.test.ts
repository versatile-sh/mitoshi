import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, runHref, type RunTab } from '../../app/route'
import { logHref } from './addresses'
import { aFollow, aJob, aStep, aSummary, aTest, aView, key } from './context.fixture'
import { menuOf, type Entry, type Facts, type Group } from './items'
import { thingAt } from './target'

const nobody: Facts = {
  here: '/',
  screen: null,
  text: false,
  gate: { mode: 'open' },
  favourite: false,
  quarantining: { allowed: true },
}

const menu = (address: string, facts: Partial<Facts> = {}): Group[] => {
  const thing = thingAt(address)
  if (!thing) throw new Error(`nothing at ${address}`)
  return menuOf(thing, { ...nobody, ...facts })
}

const labels = (groups: Group[]): string[][] => groups.map((g) => g.entries.map((e) => e.label))

const entry = (groups: Group[], id: string): Entry | undefined =>
  groups.flatMap((g) => g.entries).find((e) => e.id === id)

const ofRun = (more: Partial<ReturnType<typeof aSummary>> = {}): Partial<Facts> => {
  const run = aSummary(more)
  return { run, origin: run }
}

const firstOf = (tab: RunTab): string | undefined => labels(menu(runHref(key, { tab }), ofRun()))[0]?.[0]

const onScreen = (address: string): Partial<Facts> => {
  const at = parseRoute(address)
  return { here: address, screen: at.name === 'run' ? at : null }
}

const workflowAt = (workflow: string): string =>
  href({ name: 'repo', repo: 'acme/web', tab: 'workflows', workflow })

const toWorkflow = (workflow: string) => ({ kind: 'go', to: workflowAt(workflow) })

const ofWorkflow = (workflow: string): Group[] => menu(workflowAt(workflow))

const testAt = href({ name: 'e2e', repo: 'acme/web', test: 'abc' })

const commandOf = (framework: 'cypress' | 'junit'): Entry | undefined =>
  entry(menu(testAt, { test: { ...aTest, framework } }), 'copy-command')

describe('the menu of a run', () => {
  it('goes from reading it to running it again', () => {
    expect(labels(menu(runHref(key), ofRun({ conclusion: 'failure' })))).toEqual([
      ['Open run', 'Open in new tab', 'Open on GitHub'],
      ['Copy link', 'Copy for AI'],
      ['Runs of this workflow', 'Runs of this branch'],
      ['Run all jobs again', 'Run failed jobs again'],
    ])
  })

  it('says which part of the run a link opens', () => {
    expect(firstOf('tests')).toBe('Open tests')
    expect(firstOf('shards')).toBe('Open split jobs')
    expect(firstOf('compare')).toBe('Open comparison')
    expect(firstOf('summary')).toBe('Open run')
  })

  it('offers the failed jobs only when some failed', () => {
    expect(entry(menu(runHref(key), ofRun()), 'rerun-failed')).toBeUndefined()
  })

  it('offers to cancel it while it runs, and then nothing else that changes it', () => {
    const groups = menu(runHref(key), ofRun({ status: 'in_progress' }))
    expect(labels(groups).at(-1)).toEqual(['Cancel run'])
    expect(entry(groups, 'cancel')).not.toHaveProperty('disabled')
  })

  it('greys out what this reader may not do and says why', () => {
    const last = menu(runHref(key), { ...ofRun(), gate: { mode: 'locked', reason: 'Only an admin' } }).at(-1)
    expect(last?.note).toBe('Only an admin')
    expect(last?.entries.every((e) => e.disabled)).toBe(true)
  })

  it('greys the same items out until the server and the run are known', () => {
    expect(entry(menu(runHref(key), { ...ofRun(), gate: null }), 'rerun')?.disabled).toBe(true)
    const unknown = menu(runHref(key))
    expect(entry(unknown, 'rerun')?.disabled).toBe(true)
    expect(entry(unknown, 'workflow')?.disabled).toBe(true)
    expect(entry(unknown, 'branch')?.disabled).toBe(true)
  })

  it('leads to the workflow by its file, or by its name when only that is known', () => {
    const path = '.github/workflows/ci.yml'
    expect(entry(menu(runHref(key), ofRun()), 'workflow')?.act).toEqual(toWorkflow('ci'))
    expect(
      entry(menu(runHref(key), { run: aView([], { workflow_path: path }).run }), 'workflow')?.act,
    ).toEqual(toWorkflow(path))
  })

  it('has nothing to do with GitHub for a run of this machine', () => {
    const groups = menu(runHref({ ...key, repo: 'local/web' }), ofRun({ repo: 'local/web' }))
    expect(entry(groups, 'github')).toBeUndefined()
    expect(entry(groups, 'rerun')).toBeUndefined()
  })

  it('can be followed while it goes on', () => {
    const going = ofRun({ status: 'in_progress' })
    const groups = menu(runHref(key), { ...going, follow: null })
    expect(labels(groups)[1]).toEqual(['Follow'])
    expect(entry(groups, 'follow')?.act).toEqual({ kind: 'follow', on: true })
    expect(entry(menu(runHref(key), { ...ofRun(), follow: null }), 'follow')).toBeUndefined()
    expect(entry(menu(runHref(key), going), 'follow')).toBeUndefined()
  })

  it('is followed until somebody stops it, also once it is over', () => {
    const over = aFollow({ status: 'completed', conclusion: 'success' })
    const stop = (follow: Facts['follow']) => entry(menu(runHref(key), { ...ofRun(), follow }), 'unfollow')
    expect(stop(aFollow())).toMatchObject({ label: 'Stop following', act: { kind: 'follow', on: false } })
    expect(stop(over)?.label).toBe('Remove from Following')
    expect(entry(menu(runHref(key), { ...ofRun(), follow: over }), 'follow')).toBeUndefined()
  })

  it('leaves out the way to the address on screen', () => {
    expect(entry(menu(runHref(key), { ...ofRun(), here: runHref(key) }), 'open')).toBeUndefined()
  })
})

const jobAt = runHref(key, { tab: 'jobs', job: 7 })

const logOf = (more: Parameters<typeof aJob>[1]) => entry(menu(jobAt, { job: aJob(7, more) }), 'log')

describe('the menu of a job', () => {
  const address = jobAt

  it('offers its failing lines when it failed, or when nobody knows', () => {
    expect(labels(menu(address, { job: aJob(7, { conclusion: 'failure' }) }))).toEqual([
      ['Open job', 'Open job log', 'Open in new tab', 'Open on GitHub'],
      ['Copy link', 'Copy failing lines'],
    ])
    expect(entry(menu(address), 'copy-failing')).toBeDefined()
    expect(entry(menu(address, { job: aJob(7) }), 'copy-failing')).toBeUndefined()
    expect(entry(menu(address, ofRun({ conclusion: 'failure' })), 'copy-failing')).toBeDefined()
    expect(entry(menu(address, ofRun({ conclusion: 'success' })), 'copy-failing')).toBeUndefined()
  })

  it('opens its log in the app', () => {
    expect(entry(menu(address), 'log')?.act).toEqual({ kind: 'go', to: logHref(key, 7) })
  })

  it('has no way to a log that is not there', () => {
    expect(logOf({})).toBeDefined()
    expect(logOf({ status: 'in_progress', conclusion: '' })).toBeDefined()
    expect(logOf({ conclusion: 'skipped' })).toBeUndefined()
    expect(logOf({ status: 'queued', conclusion: '', started_at: '' })).toBeUndefined()
  })

  it('opens beside the canvas or the timeline it was found on', () => {
    const groups = menu(address, onScreen(runHref(key, { tab: 'graph' })))
    expect(entry(groups, 'open')?.act).toEqual({
      kind: 'go',
      to: runHref(key, { tab: 'graph', job: 7 }),
    })
    expect(entry(groups, 'log')?.act).toEqual({
      kind: 'go',
      to: runHref(key, { tab: 'graph', job: 7, pane: 'logs' }),
    })
  })

  it('starts with the text when the row shows a line of its log', () => {
    const [first] = menu(address, { text: true })
    expect(first?.entries).toMatchObject([{ label: 'Copy line', act: { kind: 'copy', what: 'line' } }])
  })
})

describe('the menu of a step', () => {
  const address = logHref(key, 7, { step: 3 })
  const command = (name: string, more = {}, job = {}) => {
    const step = aStep(3, name, more)
    return entry(menu(address, { step, job: aJob(7, { step_views: [step], ...job }) }), 'copy-command')
  }

  it('opens its log here and on GitHub at the step', () => {
    const groups = menu(address, { step: aStep(3, 'Unit tests'), job: aJob(7) })
    expect(labels(groups)).toEqual([
      ['Open step log', 'Open in new tab', 'Open step on GitHub'],
      ['Copy link', 'Copy command'],
    ])
    expect(entry(groups, 'github')?.act).toEqual({
      kind: 'out',
      to: 'https://github.com/acme/web/actions/runs/42/job/7#step:3:1',
    })
  })

  it('has a command only when a script ran and its log can be read', () => {
    expect(command('Unit tests')).toBeDefined()
    expect(command('Run pnpm test')).toBeDefined()
    expect(command('Run actions/checkout@v5')).toBeUndefined()
    expect(command('Set up job')).toBeUndefined()
    expect(command('Unit tests', { conclusion: 'skipped' })).toBeUndefined()
    expect(command('Unit tests', { status: 'in_progress' })).toBeUndefined()
    expect(command('Unit tests', {}, { status: 'in_progress' })).toBeUndefined()
  })
})

describe('the menu of a step without a log', () => {
  const address = logHref(key, 7, { step: 3 })
  const of = (more: Parameters<typeof aStep>[2], at = address) =>
    menu(at, { step: aStep(3, 'Unit tests', more), job: aJob(7) })

  it('leads only to GitHub and says why', () => {
    const [only, ...rest] = of({ conclusion: 'skipped' })
    expect(rest).toEqual([])
    expect(only?.entries.map((e) => e.label)).toEqual(['Open step on GitHub'])
    expect(only?.note).toContain('Skipped')
  })

  it('says of one that waits for its turn that it has not started', () => {
    for (const status of ['queued', 'pending'] as const)
      expect(of({ status, conclusion: '' })[0]?.note).toContain('Not started')
  })

  it('leads to its job when GitHub does not know it', () => {
    const local = logHref({ ...key, repo: 'local/web' }, 7, { step: 3 })
    expect(of({ conclusion: 'skipped' }, local)[0]?.entries.map((e) => e.label)).toEqual(['Open job'])
  })

  it('leaves a running and a failed step their log', () => {
    expect(entry(of({ status: 'in_progress', conclusion: '' }), 'open')?.label).toBe('Open step log')
    expect(entry(of({ conclusion: 'failure' }), 'open')?.label).toBe('Open step log')
  })
})

const lineAt = logHref(key, 7, { step: 3, line: 120 })

const openFrom = (address: string) => entry(menu(lineAt, onScreen(address)), 'open')

describe('the menu of a line', () => {
  it('copies first', () => {
    expect(labels(menu(lineAt))).toEqual([
      ['Copy line', 'Copy link to line'],
      ['Open in job log', 'Open in new tab', 'Open step on GitHub'],
    ])
  })

  it('leaves out the way to the log it was found in', () => {
    expect(openFrom(logHref(key, 7, { step: 3, line: 4 }))).toBeUndefined()
    expect(openFrom(runHref(key, { tab: 'jobs', pane: 'logs' }))).toBeUndefined()
    expect(openFrom(runHref(key, { tab: 'canvas', job: 7, step: 3 }))).toBeUndefined()
    expect(openFrom(runHref(key, { tab: 'canvas', job: 7 }))).toBeDefined()
    expect(openFrom(runHref(key, { tab: 'failures', job: 7, line: 4 }))).toBeDefined()
    expect(openFrom(logHref(key, 8))).toBeDefined()
  })
})

describe('the menu of a pull request', () => {
  const address = href({ name: 'pr', repo: 'acme/web', number: 9 })

  it('copies its branch when it is known', () => {
    const pr = { repo: 'acme/web', number: 9, branch: 'fix/cart', url: 'https://github.com/acme/web/pull/9' }
    expect(labels(menu(address, { pr }))).toEqual([
      ['Open pull request', 'Open in new tab', 'Open on GitHub'],
      ['Copy link', 'Copy branch name'],
    ])
    expect(entry(menu(address), 'copy-branch')).toBeUndefined()
  })
})

describe('the menu of a changed file', () => {
  it('opens its changes here and on GitHub, and copies its path', () => {
    const groups = menu(href({ name: 'pr', repo: 'acme/web', number: 41, tab: 'files', file: 'go.mod' }))
    expect(labels(groups)).toEqual([
      ['Open changes', 'Open in new tab', 'Open on GitHub'],
      ['Copy link', 'Copy path'],
    ])
    expect(entry(groups, 'github')?.act).toEqual({
      kind: 'out',
      to: 'https://github.com/acme/web/pull/41/files#diff-33ef32bf6c23acb95f5902d7097b7a1d5128ca061167ec0716715b0b9eeaa5f6',
    })
  })
})

describe('the menu of a test', () => {
  const inRun = runHref(key, { tab: 'tests', tests: { test: 'abc' } })

  it('opens it in its run and through time', () => {
    expect(labels(menu(inRun, { test: aTest }))).toEqual([
      ['Open test', 'Open history', 'Open in new tab'],
      ['Copy link', 'Copy test name', 'Copy test command'],
      ['Quarantine this test'],
    ])
    expect(labels(menu(testAt, { test: aTest }))[0]).toEqual(['Open history', 'Open in new tab'])
  })

  it('says when a command runs more than the test, and has none for a tool without one', () => {
    expect(commandOf('cypress')?.label).toBe('Copy command of its file')
    expect(commandOf('junit')).toBeUndefined()
  })

  it('lifts a quarantine that still holds', () => {
    const quarantine = { repo: 'acme/web', suite: 's', name: 'n', actor: 'ana', at: '2026-12-01T00:00:00Z' }
    const last = (expired: boolean) =>
      labels(menu(testAt, { test: { ...aTest, quarantine: { ...quarantine, expired } } })).at(-1)
    expect(last(false)).toEqual(['Lift quarantine'])
    expect(last(true)).toEqual(['Quarantine this test'])
  })

  it('says why a reader may not quarantine', () => {
    const last = menu(testAt, { test: aTest, quarantining: { allowed: false, reason: 'Only an admin' } }).at(
      -1,
    )
    expect(last).toMatchObject({ note: 'Only an admin', entries: [{ id: 'quarantine', disabled: true }] })
  })
})

describe('the menu of a repository, a workflow and a page', () => {
  it('turns a favourite over', () => {
    const address = href({ name: 'repo', repo: 'acme/web', tab: 'overview' })
    expect(labels(menu(address))).toEqual([
      ['Open repository', 'Open in new tab', 'Open on GitHub'],
      ['Add to favourites'],
      ['Copy link', 'Copy name'],
    ])
    expect(entry(menu(address, { favourite: true }), 'favourite')?.label).toBe('Remove from favourites')
  })

  it('opens a workflow on GitHub when its file is known', () => {
    expect(labels(ofWorkflow('.github/workflows/ci.yml'))).toEqual([
      ['Open workflow', 'Open in new tab', 'Open on GitHub'],
      ['Copy link'],
    ])
    expect(entry(ofWorkflow('Nightly'), 'github')).toBeUndefined()
  })

  it('keeps to the link for a page', () => {
    expect(labels(menu(href({ name: 'runs' })))).toEqual([['Open page', 'Open in new tab'], ['Copy link']])
  })
})
