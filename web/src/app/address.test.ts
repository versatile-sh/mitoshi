import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from './address.fixture'

const openAt = async (address: string) => {
  vi.resetModules()
  const browser = openBrowser(address)
  return { browser, ...(await import('./address')) }
}

afterEach(() => vi.unstubAllGlobals())

describe('an address from before the paths', () => {
  it.each([
    ['/#/', '/'],
    ['/?demo#/', '/?demo'],
    ['/#/run/acme/web/12/1', '/run/acme/web/12/1'],
    ['/?range=7d&var-branch=main#/runs?status=failed', '/runs?status=failed&range=7d&var-branch=main'],
    [
      '/?demo&run=live&sync=on-demand#/run/a/b/1/1?tab=tests',
      '/run/a/b/1/1?tab=tests&demo=live&sync=on-demand',
    ],
    ['/?viewPanel=cost-by-day#/cost', '/cost?viewPanel=cost-by-day'],
    ['/?q=level%3Aerror&range=7d#/logs?view=repeated', '/logs?view=repeated&q=level%3Aerror&range=7d'],
    ['/?q=level%3Aerror#/r/acme/web/logs', '/r/acme/web/logs?q=level%3Aerror'],
    ['/setup#/setup?token=abc', '/setup?token=abc'],
    ['/#/runs?q=#69', '/runs?q=%2369'],
  ])('is written the way it is now: %s', async (before, now) => {
    const { browser } = await openAt(before)
    expect(browser.bar()).toBe(now)
  })

  it('leaves the words of the log search behind on a page that has no such search', async () => {
    const { browser } = await openAt('/?q=level%3Aerror&range=7d#/runs')
    expect(browser.bar()).toBe('/runs?range=7d')
  })

  it('stays on this server, whatever stands behind the hash', async () => {
    expect((await openAt('/#//evil.example/x')).browser.bar()).toBe('/evil.example/x')
    expect((await openAt('/#/\\evil.example/x')).browser.bar()).toBe('/evil.example/x')
  })

  it('opens the page in a tab that already runs, and takes nothing along that belongs to the page before', async () => {
    const { browser, onPlace, place } = await openAt('/runs?status=failed&demo')
    const heard = vi.fn()
    onPlace(() => heard(place()))
    browser.follow('#/run/acme/web/12/1?tab=jobs')
    expect(heard.mock.calls).toEqual([['/run/acme/web/12/1?tab=jobs']])
    expect(browser.bar()).toBe('/run/acme/web/12/1?tab=jobs&demo')
  })
})

describe('an address of now', () => {
  it.each(['/runs?status=failed&demo', '/run/acme/web/12/1?tab=jobs#content'])(
    'stays as it is, also with a part of the page behind the hash: %s',
    async (address) => {
      expect((await openAt(address)).browser.bar()).toBe(address)
    },
  )

  it('has a place and a part every page has in common', async () => {
    const { place, shared } = await openAt('/runs?range=7d&status=failed&var-branch=main&q=a+b')
    expect(place()).toBe('/runs?status=failed&q=a+b')
    expect(shared()).toBe('?range=7d&var-branch=main')
  })
})

describe('a place whose query is edited', () => {
  it('keeps the page and the filters nobody touched', async () => {
    const { editPlace } = await openAt('/')
    expect(editPlace('/insights?severity=high&new=1', (q) => q.delete('new'))).toBe('/insights?severity=high')
  })

  it('has no question mark left behind the last filter', async () => {
    const { editPlace } = await openAt('/')
    expect(editPlace('/insights?new=1', (q) => q.delete('new'))).toBe('/insights')
  })

  it('reads a value back the way it was written', async () => {
    const { editPlace, queryOf } = await openAt('/')
    const next = editPlace('/failures', (q) => q.set('test', 'a & b = "c"?'))
    expect(queryOf(next).get('test')).toBe('a & b = "c"?')
  })
})

describe('the address of another place', () => {
  it('keeps what every page has in common, except where it says so itself', async () => {
    const { addressOf } = await openAt('/runs?status=failed&range=7d&demo')
    expect(addressOf('/pr/acme/web/7?tab=files')).toBe('/pr/acme/web/7?tab=files&range=7d&demo')
    expect(addressOf('/runs?range=24h')).toBe('/runs?demo&range=24h')
  })

  it('is the link to send once the host stands before it', async () => {
    const { linkTo } = await openAt('/runs?range=7d')
    expect(linkTo('/repos')).toBe('https://ci.example/repos?range=7d')
  })
})

describe('a move', () => {
  it('to another place is an entry of the history and tells only who asked for the place', async () => {
    const { browser, onPlace, onShared, place, push } = await openAt('/runs?range=7d')
    const [moved, changed] = [vi.fn(), vi.fn()]
    onPlace(moved)
    onShared(changed)
    push('/run/acme/web/12/1')
    expect(browser.bar()).toBe('/run/acme/web/12/1?range=7d')
    expect([moved.mock.calls.length, changed.mock.calls.length]).toEqual([1, 0])
    browser.back()
    expect(place()).toBe('/runs')
    expect(moved).toHaveBeenCalledTimes(2)
  })

  it('in place adds no entry, and none tells anybody when nothing changed', async () => {
    const { browser, onPlace, replacePlace } = await openAt('/runs?demo')
    const moved = vi.fn()
    onPlace(moved)
    replacePlace('/runs?status=failed')
    replacePlace('/runs?status=failed')
    expect(browser.bar()).toBe('/runs?status=failed&demo')
    expect(history.length).toBe(1)
    expect(moved).toHaveBeenCalledTimes(1)
  })

  it('of the time range keeps the place and tells only who asked for the common part', async () => {
    const { browser, onPlace, onShared, replaceShared } = await openAt('/runs?status=failed&range=7d')
    const [moved, changed] = [vi.fn(), vi.fn()]
    onPlace(moved)
    const stop = onShared(changed)
    replaceShared((q) => q.set('range', '24h'))
    expect(browser.bar()).toBe('/runs?status=failed&range=24h')
    expect([moved.mock.calls.length, changed.mock.calls.length]).toEqual([0, 1])
    stop()
    replaceShared((q) => q.delete('range'))
    expect(browser.bar()).toBe('/runs?status=failed')
    expect(changed).toHaveBeenCalledTimes(1)
  })

  it('is settled before anybody hears of it', async () => {
    const { browser, onPlace, place, push, rewrite, settleWith } = await openAt('/pulls?demo')
    settleWith(() => place().startsWith('/pulls') && rewrite('/prs'))
    expect(browser.bar()).toBe('/prs?demo')
    const heard: string[] = []
    onPlace(() => heard.push(place()))
    push('/repos')
    push('/pulls')
    expect(heard).toEqual(['/repos', '/prs'])
  })
})
