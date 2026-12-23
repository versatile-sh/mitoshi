import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createWanted, type Host } from './wanted'

type Handler = Parameters<NonNullable<Host['addEventListener']>>[1]

const page = () => {
  const handlers = new Map<string, Handler>()
  const host = {
    innerHeight: 900,
    addEventListener: (type: string, heard: Handler) => void handlers.set(type, heard),
    removeEventListener: (type: string) => void handlers.delete(type),
  }
  const fire = (type: string, of: object = {}) => {
    const e = new Event(type)
    for (const [name, value] of Object.entries(of)) Object.defineProperty(e, name, { value })
    handlers.get(type)?.(e)
  }
  return { host, handlers, fire, wanted: createWanted(host) }
}

const panel = (scrollTop: number) => ({ scrollTop, isConnected: true })

describe('createWanted', () => {
  let at: ReturnType<typeof page>
  let ask: ReturnType<typeof vi.fn<(all: boolean) => void>>
  let leave: () => void

  beforeEach(() => {
    at = page()
    ask = vi.fn<(all: boolean) => void>()
    leave = at.wanted.follow()
  })

  it('asks for nothing while nobody scrolls', () => {
    at.wanted.when(ask)
    expect(ask).not.toHaveBeenCalled()
  })

  it('asks for the next rows when a panel is scrolled down', () => {
    at.wanted.when(ask)
    at.fire('scroll', { target: panel(1) })
    expect(ask.mock.calls).toEqual([[false]])
  })

  it('asks for the next rows when the window changes its size', () => {
    at.wanted.when(ask)
    at.fire('resize')
    expect(ask.mock.calls).toEqual([[false]])
  })

  it('knows the page itself as what scrolls', () => {
    at.wanted.when(ask)
    at.fire('scroll', { target: { scrollingElement: panel(1) } })
    expect(ask).toHaveBeenCalledTimes(1)
  })

  it.each([
    ['Control and F', { key: 'f', ctrlKey: true }],
    ['Command and F', { key: 'f', metaKey: true }],
    ['F3', { key: 'F3' }],
  ])('asks for every row when the browser searches the page with %s', (_, e) => {
    at.wanted.when(ask)
    at.fire('keydown', e)
    expect(ask.mock.calls).toEqual([[true]])
  })

  it.each([
    ['a letter', { key: 'f' }],
    ['another shortcut', { key: 'k', ctrlKey: true }],
  ])('takes %s for no search', (_, e) => {
    at.wanted.when(ask)
    at.fire('keydown', e)
    expect(ask).not.toHaveBeenCalled()
  })

  describe('with a panel that stands scrolled', () => {
    const lines = panel(400)

    beforeEach(() => {
      lines.scrollTop = 400
      lines.isConnected = true
      at.fire('scroll', { target: lines })
    })

    it('asks right away, also for a list that comes later', () => {
      at.wanted.when(ask)
      expect(ask.mock.calls).toEqual([[false]])
    })

    it('waits again once it is back at its start', () => {
      lines.scrollTop = 0
      at.fire('scroll', { target: lines })
      at.wanted.when(ask)
      expect(ask).not.toHaveBeenCalled()
    })

    it('forgets it when it left the page', () => {
      lines.isConnected = false
      at.wanted.when(ask)
      expect(ask).not.toHaveBeenCalled()
    })
  })

  it('asks a list no more that is gone', () => {
    at.wanted.when(ask)()
    at.fire('scroll', { target: panel(1) })
    expect(ask).not.toHaveBeenCalled()
  })

  it('listens for as long as one list is on the page', () => {
    const second = at.wanted.follow()
    leave()
    expect(at.handlers.size).toBe(3)
    second()
    expect(at.handlers.size).toBe(0)
  })

  it('reads the height of the window once for each size', () => {
    expect(at.wanted.height()).toBe(900)
    at.host.innerHeight = 1400
    expect(at.wanted.height()).toBe(900)
    at.fire('resize')
    expect(at.wanted.height()).toBe(1400)
  })
})
