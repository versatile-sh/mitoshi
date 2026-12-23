import { describe, expect, it } from 'vite-plus/test'
import { href } from '../../app/route'
import type { Doing } from '../context/useActs'
import { appActs, panelActs, runActs, screenActs, type AppDoings, type Reach } from './acts'
import type { Entry } from './entry'
import { known, run } from './testData'

const NO_WORK = undefined

const noop = () => {}

const reach = (over: Partial<Reach> = {}): Reach => ({
  queries: {},
  known: known(),
  here: '/runs',
  only: null,
  org: 'acme',
  isFavourite: () => false,
  quarantining: { allowed: true },
  act: () => NO_WORK,
  ...over,
})

const rows = (entries: Entry[]) => entries.map(({ item }) => [item.label, item.detail])

const app = (over: Partial<AppDoings> = {}): AppDoings => ({
  ask: null,
  sidebar: null,
  theme: { dark: true, toggle: noop },
  org: { open: 'acme', all: ['acme', 'other', 'local'], change: noop },
  refresh: noop,
  help: noop,
  range: noop,
  ...over,
})

const labels = (over: Partial<AppDoings> = {}) => appActs(app(over)).map((e) => e.item.label)

describe('the actions on what is on screen', () => {
  it('are those of the right button, for a run and for its repository', () => {
    const list = rows(screenActs(reach({ here: '/run/acme/web/7/1', only: 'acme/web' })))
    expect(list).toContainEqual(['Copy for AI', 'id 7 · web'])
    expect(list).toContainEqual(['Add to favourites', 'web'])
    expect(list.map(([label]) => label)).not.toContain('Open run')
    expect(list.map(([label]) => label)).not.toContain('Open in new tab')
  })

  it.each([
    ['a job', '/run/acme/web/7/1?tab=jobs&job=3', ['Open job log', 'Copy link', 'Copy failing lines']],
    ['a step', '/run/acme/web/7/1?tab=jobs&job=3&step=2', ['Copy link', 'Copy command']],
    ['a line', '/run/acme/web/7/1?tab=jobs&job=3&step=2&line=9', ['Copy line', 'Copy link to line']],
    [
      'a test',
      href({ name: 'e2e', repo: 'acme/web', test: 'ab12' }),
      ['Copy link', 'Copy test name', 'Copy test command', 'Quarantine this test'],
    ],
    ['a pull request', '/pr/acme/web/41', ['Open on GitHub', 'Copy link']],
    [
      'a workflow',
      href({ name: 'repo', repo: 'acme/web', tab: 'workflows', workflow: '.github/workflows/ci.yml' }),
      ['Copy link'],
    ],
    ['a repository', '/r/acme/web', ['Open on GitHub', 'Add to favourites', 'Copy link', 'Copy name']],
  ])('are all there for %s, without the ways to open what is open already', (_, here, wanted) => {
    const all = screenActs(reach({ here })).map(({ item }) => item.label)
    expect(all).toEqual(expect.arrayContaining(wanted))
    expect(all.filter((label) => /^Open (?!(step )?on GitHub|job log|in job log)/.test(label))).toEqual([])
  })

  it('are a link to the page where there is nothing else', () => {
    expect(rows(screenActs(reach({ here: '/failures' })))).toEqual([['Copy link', 'Failures']])
  })

  it('do what the menu does, and say so', async () => {
    const done: Doing[] = []
    const act = (doing: Doing) => {
      done.push(doing)
      return Promise.resolve()
    }
    const copy = screenActs(reach({ here: '/failures', act }))[0]?.item
    await copy?.work?.()
    expect(done).toMatchObject([{ act: { kind: 'copy', what: 'link' }, thing: { href: '/failures' } }])
    expect(copy?.done).toBe('Copied')
  })
})

describe('the actions on the runs of the lists', () => {
  const going = run({ id: 1, number: 5, status: 'in_progress', conclusion: '' })
  const failed = run({ id: 2, number: 4, conclusion: 'failure' })
  const passed = run({ id: 3, number: 3 })
  const all = known({ runs: [going, failed, passed], follows: [] })

  it('follow and cancel one that goes on, and run the failed jobs of one that failed again', () => {
    expect(rows(runActs(reach({ known: all })))).toEqual([
      ['Follow', 'ci #5 · web'],
      ['Cancel run', 'ci #5 · web'],
      ['Run failed jobs again', 'ci #4 · web'],
    ])
  })

  it('are found under the other words people use for them', () => {
    const names = runActs(reach({ known: all })).map(({ item, text }) => [item.label, text.names])
    expect(names).toContainEqual(['Cancel run', expect.arrayContaining(['stop'])])
    expect(names).toContainEqual(['Run failed jobs again', expect.arrayContaining(['rerun', 'retry'])])
  })

  it('leave the run on screen to its own actions', () => {
    const here = '/run/acme/web/1/1?tab=jobs'
    expect(rows(runActs(reach({ known: all, here })))).toEqual([['Run failed jobs again', 'ci #4 · web']])
  })

  it('say on which run one of them cannot be used, and why', () => {
    const reason = 'Your role cannot do this.'
    const caps = new Map([['acme/web', { enabled: true, allowed: false, reason }]])
    const cancel = runActs(reach({ known: { ...all, caps } })).find((e) => e.item.label === 'Cancel run')
    expect(cancel?.item).toMatchObject({ disabled: true, detail: `ci #5 · web · ${reason}` })
  })
})

describe('the actions on the panels of the page', () => {
  it('give one of them the whole page, or put it back', () => {
    const [grow, back] = panelActs([
      { id: 'time', title: 'Time by workflow', large: false },
      { id: 'cost', title: 'Cost', large: true },
    ])
    expect(grow?.item).toMatchObject({ label: 'Maximise Time by workflow', icon: 'expand' })
    expect(back?.item).toMatchObject({ label: 'Restore Cost', icon: 'fit' })
  })
})

describe('the actions of the app', () => {
  it('offer the other organizations, never the one that is open', () => {
    expect(labels()).toContain('Switch to other')
    expect(labels()).toContain('Switch to Local')
    expect(labels()).not.toContain('Switch to acme')
  })

  it('offer the assistant and the menu only where they are', () => {
    expect(labels()).not.toContain('Ask Mitoshi')
    expect(labels({ ask: noop, sidebar: noop })).toEqual(
      expect.arrayContaining(['Ask Mitoshi', 'Fold or unfold the menu']),
    )
  })

  it('name the theme they change to', () => {
    expect(labels()).toContain('Use the light theme')
    expect(labels({ theme: { dark: false, toggle: noop } })).toContain('Use the dark theme')
  })
})
