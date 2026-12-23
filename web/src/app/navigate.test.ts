import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { Loaded } from '../lib/part'
import { place } from './address'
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

const reload = vi.fn()
const pushState = vi.fn()

beforeEach(() => {
  code.of.clear()
  vi.stubGlobal('location', { pathname: '/run/acme/web/7/1', search: '', reload })
  vi.stubGlobal('history', { pushState })
})

afterEach(() => {
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

describe('a click on a tab or a page', () => {
  it('changes the address at once when the code is here', () => {
    code.of.set('tests', piece(true))
    go('/run/acme/web/7/1?tab=tests')
    expect(place()).toBe('/run/acme/web/7/1?tab=tests')
    go('/logs')
    expect(place()).toBe('/logs')
  })

  it('keeps the tab on screen until the code of the next one is here', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    await settled()
    expect(place()).toBe('/run/acme/web/7/1')
    tests.land()
    await settled()
    expect(place()).toBe('/run/acme/web/7/1?tab=tests')
  })

  it('goes where the last click said, also when an earlier one loads later', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    go('/run/acme/web/7/1?tab=jobs')
    tests.land()
    await settled()
    expect(place()).toBe('/run/acme/web/7/1?tab=jobs')
  })

  it('loads the page again at the new address when its code is gone from the server', async () => {
    const tests = piece()
    code.of.set('tests', tests)
    go('/run/acme/web/7/1?tab=tests')
    tests.lose()
    await settled()
    expect(pushState).toHaveBeenCalledWith(null, '', '/run/acme/web/7/1?tab=tests')
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
