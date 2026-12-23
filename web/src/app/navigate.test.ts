import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { Loaded } from '../lib/part'
import { openBrowser } from './address.fixture'
import type { Route } from './route'

type Piece = Loaded & { land: () => void; lose: () => void }

const nothing = (): void => undefined

const piece = (here = false): Piece => {
  let warm = here
  let land = nothing
  let lose = nothing
  const loaded = new Promise<void>((resolve, reject) => {
    land = () => {
      warm = true
      resolve()
    }
    lose = () => reject(new Error('gone'))
  })
  return { isWarm: () => warm, warm: () => loaded, land: () => land(), lose: () => lose() }
}

const code = vi.hoisted(() => ({ of: new Map<string, unknown>() }))

vi.mock('./pages', () => ({
  codeOf: (route: Route) => {
    const found = code.of.get('tab' in route && route.tab ? route.tab : route.name)
    return found ? [found] : []
  },
}))

const { go } = await import('./navigate')

const settled = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve))
}

let browser: ReturnType<typeof openBrowser>

beforeEach(() => {
  code.of.clear()
  browser = openBrowser('/run/acme/web/7/1?range=7d')
})

afterEach(() => vi.unstubAllGlobals())

describe('a click on a tab or a page', () => {
  it('changes the address at once when the code is here', () => {
    code.of.set('tests', piece(true))
    go('/run/acme/web/7/1?tab=tests')
    expect(browser.bar()).toBe('/run/acme/web/7/1?tab=tests&range=7d')
    go('/logs')
    expect(browser.bar()).toBe('/logs?range=7d')
  })

  it('is an entry of the history only when it changes something, a filter the link says included', () => {
    go('/run/acme/web/7/1')
    go('/run/acme/web/7/1?range=7d')
    expect(history.length).toBe(1)
    go('/queue?var-repo=acme%2Fweb')
    go('/queue')
    go('/queue?var-repo=acme/web')
    expect(history.length).toBe(2)
    go('/queue?var-repo=acme/api')
    expect(browser.bar()).toBe('/queue?range=7d&var-repo=acme/api')
    expect(history.length).toBe(3)
  })

  it('keeps the tab on screen until the code of the next one is here', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    await settled()
    expect(browser.bar()).toBe('/run/acme/web/7/1?range=7d')
    tests.land()
    await settled()
    expect(browser.bar()).toBe('/run/acme/web/7/1?tab=tests&range=7d')
  })

  it('goes where the last click said, also when an earlier one loads later', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    go('/run/acme/web/7/1?tab=jobs')
    tests.land()
    await settled()
    expect(browser.bar()).toBe('/run/acme/web/7/1?tab=jobs&range=7d')
  })

  it('loads the page again at the new address when its code is gone from the server', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    tests.lose()
    await settled()
    expect(browser.assign.mock.calls).toEqual([['/run/acme/web/7/1?tab=tests&range=7d']])
  })
})
