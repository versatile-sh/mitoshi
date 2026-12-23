import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser, openTab } from './address.fixture'
import { heldAlone, narrowedBy, narrowedTo, oneIn, showsOne, underFilter, withoutStale } from './narrow'

afterEach(() => vi.unstubAllGlobals())

const none: ReadonlySet<string> = new Set()

describe('what a filter holds', () => {
  it('is its only value, and nothing while it has several', () => {
    expect(oneIn(new URLSearchParams('range=7d&var-repo=o/r'), 'repo')).toBe('o/r')
    for (const query of ['', 'var-repo=', 'var-repo=o/r&var-repo=o/s'])
      expect(oneIn(new URLSearchParams(query), 'repo')).toBeUndefined()
  })

  it('is said without the filters that hold several values, and those no page is narrowed by', () => {
    expect(
      heldAlone('?range=7d&var-repo=o/r&var-workflow=build%20%26%20test&var-ref=pr&var-branch=main'),
    ).toBe('var-repo=o%2Fr&var-workflow=build+%26+test&var-ref=pr')
    expect(heldAlone('?var-repo=o/r&var-repo=o/s&var-workflow=ci')).toBe('var-workflow=ci')
    expect(heldAlone('')).toBe('')
  })
})

describe('the filters that narrow a page', () => {
  it('are those that all it shows can be narrowed by', () => {
    expect(narrowedBy({ name: 'tuning' })).toEqual(['repo', 'workflow'])
    expect(narrowedBy({ name: 'tuning', tab: 'storage' })).toEqual(['repo'])
    expect(narrowedBy({ name: 'delivery' })).toEqual(['repo'])
    expect(narrowedBy({ name: 'cost' })).toEqual(['repo', 'workflow', 'ref'])
    expect(narrowedBy({ name: 'e2e' })).toEqual(['repo'])
    for (const name of ['flaky', 'profile', 'interface'] as const)
      expect(narrowedBy({ name }), name).toEqual(['repo'])
  })

  it('are none on a page that lists the rows of several repositories', () => {
    expect(narrowedBy({ name: 'runs' })).toEqual([])
    expect(showsOne({ name: 'runs' })).toBe(false)
    expect(showsOne({ name: 'queue' })).toBe(true)
  })

  it('are none on the page of one thing, which is of one repository', () => {
    expect(showsOne({ name: 'e2e', repo: 'o/r', test: 'ab12' })).toBe(false)
  })
})

describe('a place that says its filters', () => {
  it('has them after what is its own, as the address bar writes them', () => {
    expect(narrowedTo('/tests?tab=runs', { only: 'o/r' })).toBe('/tests?tab=runs&var-repo=o/r')
    expect(narrowedTo('/cost', { only: 'o/r', workflow: 'build & test', ref: 'pr' })).toBe(
      '/cost?var-repo=o/r&var-workflow=build+%26+test&var-ref=pr',
    )
    expect(narrowedTo('/tests', {})).toBe('/tests')
  })
})

describe('an address with a filter of its own, from before it was one for every page', () => {
  it.each([
    ['/trends?repo=acme/web&workflow=ci', '/trends?var-repo=acme/web&var-workflow=ci'],
    ['/trends?workflow=ci&var-repo=acme/web', '/trends?var-repo=acme/web&var-workflow=ci'],
    ['/trends?repo=acme%2Fweb&chart=rate', '/trends?chart=rate&var-repo=acme/web'],
    ['/queue?repo=acme/web&label=linux&target=60', '/queue?label=linux&target=60&var-repo=acme/web'],
    ['/delivery?repo=acme/web&list=failures', '/delivery?list=failures&var-repo=acme/web'],
    ['/tuning?tab=storage&repo=acme/web', '/tuning?tab=storage&var-repo=acme/web'],
    [
      '/tuning?tab=what-if&repo=acme/web&workflow=build%20%26%20test&edit=cache:unit',
      '/tuning?tab=what-if&edit=cache%3Aunit&var-repo=acme/web&var-workflow=build+%26+test',
    ],
  ])('leaves it to the filter of every page: %s', (before, now) => {
    expect(underFilter(before)).toBe(now)
    expect(underFilter(now)).toBe(now)
  })

  it('stays as it is on every other page, and without a value', () => {
    for (const at of ['/runs?repo=acme/web', '/trends/acme/web?repo=x', '/queue?workflow=ci', '/queue?repo='])
      expect(underFilter(at)).toBe(at)
  })
})

describe('what a page keeps for one repository or one workflow', () => {
  const deploy = '/delivery?deploy=workflow:ci&list=failures'
  const file = '/tests?tab=tests&spec=a.spec.ts&q=pays'
  const model = '/tuning?tab=what-if&edit=cache:unit'

  it('stays while the filters hold them, or the address says them', () => {
    openBrowser('/runs?var-repo=acme/web&var-workflow=ci')
    for (const at of [deploy, file, model]) expect(withoutStale(at, none)).toBe(at)
    openBrowser('/runs')
    const said = `${model}&var-repo=acme/web&var-workflow=ci`
    expect(withoutStale(said, none)).toBe(said)
  })

  it('goes when one of them changes, and leaves the rest of the page', () => {
    openBrowser('/runs?var-repo=acme/web&var-workflow=ci')
    expect(withoutStale(deploy, new Set(['var-repo']))).toBe('/delivery?list=failures')
    expect(withoutStale(deploy, new Set(['var-workflow', 'range']))).toBe(deploy)
    expect(withoutStale(file, new Set(['var-repo']))).toBe('/tests?tab=tests&q=pays')
    expect(withoutStale(model, new Set(['var-repo']))).toBe('/tuning?tab=what-if')
    expect(withoutStale(model, new Set(['var-workflow']))).toBe('/tuning?tab=what-if')
  })

  it('goes while one of them is not held, or is held with others', () => {
    for (const bar of ['/runs', '/runs?var-repo=acme/api&var-repo=acme/web&var-workflow=ci']) {
      openBrowser(bar)
      expect(withoutStale(deploy, none)).toBe('/delivery?list=failures')
      expect(withoutStale(model, none)).toBe('/tuning?tab=what-if')
    }
    openBrowser('/runs?var-repo=acme/web')
    expect(withoutStale(deploy, none)).toBe(deploy)
    expect(withoutStale(model, none)).toBe('/tuning?tab=what-if')
  })

  it('is nothing on a page whose choices hold for every repository', () => {
    openBrowser('/runs')
    for (const at of ['/queue?label=linux', '/tuning?tab=runners', '/runs?deploy=x'])
      expect(withoutStale(at, new Set(['var-repo', 'var-workflow']))).toBe(at)
  })
})

const openAt = async (address: string) => {
  vi.resetModules()
  openTab()
  const browser = openBrowser(address)
  await import('./route')
  return { browser, ...(await import('./address')) }
}

describe('the address bar', () => {
  it.each([
    ['/?range=7d#/trends?repo=acme/web&workflow=ci', '/trends?range=7d&var-repo=acme/web&var-workflow=ci'],
    ['/trends?repo=acme%2Fweb&workflow=ci', '/trends?var-repo=acme/web&var-workflow=ci'],
    ['/trends?workflow=ci&var-repo=acme/web', '/trends?var-repo=acme/web&var-workflow=ci'],
    ['/queue?repo=acme/web&demo', '/queue?demo&var-repo=acme/web'],
    ['/queue?repo=acme/web&var-repo=acme/api', '/queue?var-repo=acme/web'],
    ['/delivery?repo=acme/web', '/delivery?var-repo=acme/web'],
    ['/tuning?tab=storage&repo=acme/web', '/tuning?tab=storage&var-repo=acme/web'],
    ['/trends/acme/web', '/r/acme/web/trends'],
    ['/tests/flaky/acme/web?range=7d', '/tests/flaky?range=7d&var-repo=acme/web'],
    ['/tests/speed/acme/web?var-repo=acme/api&var-repo=acme/site', '/tests/speed?var-repo=acme/web'],
    [
      '/tests/results/acme/web/test/ab12?var-repo=acme/api',
      '/tests/results/acme/web/test/ab12?var-repo=acme/api',
    ],
  ])('says the filter of every page as soon as an old address is opened: %s', async (before, now) => {
    expect((await openAt(before)).browser.bar()).toBe(now)
  })

  it('lets the changes of a model go with its workflow, also on the way back to it', async () => {
    const { browser, push, replaceShared } = await openAt(
      '/tuning?tab=what-if&edit=cache:unit&var-repo=acme/web&var-workflow=ci',
    )
    push('/queue?label=linux')
    replaceShared((q) => q.set('var-workflow', 'release'))
    expect(browser.bar()).toBe('/queue?label=linux&var-repo=acme/web&var-workflow=release')
    browser.back()
    expect(browser.bar()).toBe('/tuning?tab=what-if&var-repo=acme/web&var-workflow=release')
  })

  it('keeps the open test when its repository is picked, and lets the file go when another one is', async () => {
    const { browser, replaceShared } = await openAt('/tests?tab=tests&open=acme/web/ab12')
    replaceShared((q) => q.set('var-repo', 'acme/web'))
    expect(browser.bar()).toBe('/tests?tab=tests&open=acme/web/ab12&var-repo=acme/web')
    const { browser: narrowed, replaceShared: pick } = await openAt(
      '/tests?tab=tests&spec=a.spec.ts&var-repo=acme/web',
    )
    pick((q) => q.set('var-repo', 'acme/api'))
    expect(narrowed.bar()).toBe('/tests?tab=tests&var-repo=acme/api')
  })

  it('takes a link at its word, with the changes to the workflow it says', async () => {
    const { browser, push } = await openAt('/tuning?var-repo=acme/web')
    const model = '/tuning?tab=what-if&edit=cache:unit&var-repo=acme/api&var-workflow=ci'
    push(model)
    expect(browser.bar()).toBe(model)
    browser.back()
    expect(browser.bar()).toBe('/tuning?var-repo=acme/web')
  })
})
