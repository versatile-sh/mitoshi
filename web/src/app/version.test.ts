import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser, openTab } from './address.fixture'
import {
  canLoadAgain,
  loadAgain,
  loadVersion,
  lookForVersion,
  scriptOf,
  versionStore,
  whenPaused,
} from './version'

const page = (script: string): string =>
  `<!doctype html><script src="/theme.js"></script><script type="module" crossorigin src="/assets/${script}"></script>`

describe('the script a page starts with', () => {
  it('is its module, whatever stands before it', () => {
    expect(scriptOf(page('index-B.js'))).toBe('/assets/index-B.js')
  })

  it('is nothing on the page of a proxy that asks to sign in', () => {
    expect(scriptOf('<!doctype html><script src="/login.js"></script>')).toBeNull()
  })
})

describe('a tab that looks for a newer version', () => {
  let served = ''
  let onScreen = '/assets/index-A.js'
  let browser: ReturnType<typeof openBrowser>

  beforeEach(() => {
    openTab()
    vi.stubGlobal('document', {
      querySelector: () => ({ getAttribute: () => onScreen }),
      querySelectorAll: () => [],
    })
    vi.stubGlobal('fetch', () => Promise.resolve(new Response(served)))
    browser = openBrowser('/runs?range=7d')
    onScreen = '/assets/index-A.js'
    versionStore.set(null)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('remembers it once the server hands it out', async () => {
    served = page('index-B.js')
    await lookForVersion()
    expect(versionStore.get()).toBe('/assets/index-B.js')
  })

  it('finds nothing while the server hands out the page on screen, or none', async () => {
    served = page('index-A.js')
    await lookForVersion()
    served = ''
    await lookForVersion()
    expect(versionStore.get()).toBeNull()
  })

  it('never goes back to a version it left, so two servers cannot throw it back and forth', async () => {
    loadVersion('/assets/index-B.js')
    onScreen = '/assets/index-B.js'
    served = page('index-A.js')
    await lookForVersion()
    expect(browser.reload).toHaveBeenCalledTimes(1)
    expect(versionStore.get()).toBeNull()
  })

  it('opens it at the page the reader goes to', () => {
    loadVersion('/assets/index-B.js', '/logs')
    expect(browser.assign.mock.calls).toEqual([['/logs?range=7d']])
    expect(browser.reload).not.toHaveBeenCalled()
  })
})

describe('a page that misses a piece of its version', () => {
  const answer = vi.fn(() => Promise.resolve(new Response('')))
  let browser: ReturnType<typeof openBrowser>

  beforeEach(() => {
    openTab()
    vi.stubGlobal('document', {
      querySelector: () => ({ getAttribute: () => '/assets/index-A.js' }),
      querySelectorAll: () => [],
    })
    vi.stubGlobal('fetch', answer)
    vi.stubGlobal('navigator', { onLine: true })
    browser = openBrowser('/runs')
  })
  afterEach(() => vi.unstubAllGlobals())

  it('loads anew once its file can be had', async () => {
    await expect(canLoadAgain('/assets/Help-1.js')).resolves.toBe(true)
    answer.mockResolvedValueOnce(new Response('', { status: 404 }))
    await expect(canLoadAgain('/assets/Help-1.js')).resolves.toBe(false)
    answer.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await expect(canLoadAgain('/assets/Help-1.js')).resolves.toBe(false)
  })

  it('does not load again and again: once a minute at most', async () => {
    loadAgain()
    expect(browser.reload).toHaveBeenCalledTimes(1)
    await expect(canLoadAgain('/assets/Help-1.js')).resolves.toBe(false)
    await expect(canLoadAgain(null)).resolves.toBe(false)
  })
})

describe('a pause of the reader', () => {
  const listeners = new Map<string, () => void>()
  let focused = true
  let open: object | null = null

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'performance'] })
    vi.stubGlobal('addEventListener', (type: string, run: () => void) => void listeners.set(type, run))
    vi.stubGlobal('removeEventListener', (type: string) => void listeners.delete(type))
    vi.stubGlobal('getSelection', () => ({ isCollapsed: true }))
    vi.stubGlobal('document', { hidden: false, hasFocus: () => focused, querySelector: () => open })
    focused = true
    open = null
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    listeners.clear()
  })

  it('comes four quiet seconds after the last touch', () => {
    const run = vi.fn()
    whenPaused(run)
    vi.advanceTimersByTime(3000)
    listeners.get('pointermove')?.()
    vi.advanceTimersByTime(3600)
    expect(run).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1000)
    expect(run).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(9000)
    expect(run).toHaveBeenCalledTimes(1)
  })

  it('is at once in a window the reader does not look at', () => {
    const run = vi.fn()
    focused = false
    whenPaused(run)
    vi.advanceTimersByTime(400)
    expect(run).toHaveBeenCalledTimes(1)
  })

  it('does not come while a dialog is open, nor after it was called off', () => {
    const run = vi.fn()
    open = {}
    const stop = whenPaused(run)
    vi.advanceTimersByTime(20_000)
    stop()
    open = null
    vi.advanceTimersByTime(20_000)
    expect(run).not.toHaveBeenCalled()
  })
})
