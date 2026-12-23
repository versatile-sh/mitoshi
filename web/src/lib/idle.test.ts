import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { whenIdle } from './idle'

afterEach(() => void vi.unstubAllGlobals())

const nothing = (): void => undefined

describe('work for an idle browser', () => {
  it('waits four seconds at most, or as long as it says', () => {
    const requestIdleCallback = vi.fn(() => 1)
    vi.stubGlobal('window', { requestIdleCallback })
    whenIdle(nothing)
    whenIdle(nothing, 400)
    expect(requestIdleCallback.mock.calls).toEqual([
      [nothing, { timeout: 4000 }],
      [nothing, { timeout: 400 }],
    ])
  })

  it('waits for a moment where the browser does not say when it is idle', () => {
    const setTimeout = vi.fn(() => 1)
    vi.stubGlobal('window', { setTimeout })
    whenIdle(nothing)
    whenIdle(nothing, 400)
    expect(setTimeout.mock.calls).toEqual([
      [nothing, 1500],
      [nothing, 400],
    ])
  })

  it('is given back with the answer', () => {
    const cancelIdleCallback = vi.fn()
    vi.stubGlobal('window', { requestIdleCallback: () => 7, cancelIdleCallback })
    whenIdle(nothing)()
    expect(cancelIdleCallback).toHaveBeenCalledWith(7)
  })
})
