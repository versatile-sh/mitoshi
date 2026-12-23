import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { listenHands, wheelFactor, type Hands } from './gestures'

const surface = () =>
  Object.assign(new EventTarget(), {
    dataset: {},
    isConnected: true,
    setPointerCapture: () => undefined,
    getBoundingClientRect: () => ({ left: 100, top: 50 }),
  })

const click = (host: EventTarget) => {
  const e = new Event('click', { cancelable: true })
  const stopped = vi.spyOn(e, 'stopPropagation')
  host.dispatchEvent(e)
  return { prevented: e.defaultPrevented, stopped: stopped.mock.calls.length > 0 }
}

describe('wheelFactor', () => {
  it('undoes itself when the wheel goes back', () => {
    expect(wheelFactor(-12) * wheelFactor(12)).toBeCloseTo(1)
  })

  it('is small for a trackpad, and the same for every mouse wheel however far one notch says it went', () => {
    expect(wheelFactor(-2)).toBeCloseTo(1.02)
    expect(wheelFactor(-100)).toBe(wheelFactor(-480))
    expect(wheelFactor(-100)).toBeGreaterThan(1.2)
  })
})

describe('the hands on a surface', () => {
  const told: string[] = []
  const hands: Hands = {
    pan: (dx, dy) => told.push(`pan ${dx} ${dy}`),
    zoom: (factor, at) => told.push(`zoom ${factor.toFixed(2)} at ${at.x} ${at.y}`),
    scroll: (dx, dy) => told.push(`scroll ${dx} ${dy}`) > 0,
    moving: () => undefined,
  }
  let host = surface()
  let stop: (() => void) | undefined
  const send = (type: string, over: object): Event => {
    const e = Object.assign(new Event(type, { cancelable: true }), over)
    host.dispatchEvent(e)
    return e
  }
  const pointer = (type: string, pointerId: number, x: number, y: number) =>
    send(`pointer${type}`, { pointerId, pointerType: 'mouse', button: 0, buttons: 1, clientX: x, clientY: y })

  beforeEach(() => {
    vi.useFakeTimers()
    told.length = 0
    host = surface()
    stop = listenHands(host, hands)
  })

  afterEach(() => {
    stop?.()
    vi.useRealTimers()
  })

  it('move the picture once they went further than a shaky click', () => {
    pointer('down', 1, 200, 200)
    pointer('move', 1, 202, 201)
    expect(told).toEqual([])
    pointer('move', 1, 210, 206)
    pointer('move', 1, 215, 206)
    expect(told).toEqual(['pan 10 6', 'pan 5 0'])
  })

  it('press nothing when a drag ends on a button, and press again afterwards', () => {
    pointer('down', 1, 200, 200)
    pointer('move', 1, 260, 200)
    pointer('up', 1, 260, 200)
    expect(click(host)).toEqual({ prevented: true, stopped: true })
    pointer('down', 1, 260, 200)
    pointer('up', 1, 260, 200)
    expect(click(host)).toEqual({ prevented: false, stopped: false })
  })

  it('zoom between two fingers', () => {
    pointer('down', 1, 200, 200)
    pointer('down', 2, 300, 200)
    pointer('move', 2, 400, 200)
    expect(told).toEqual(['zoom 2.00 at 200 150', 'pan 50 0'])
  })

  it('zoom at the pointer with Ctrl and the wheel, and scroll with the wheel alone', () => {
    const wheel = {
      deltaX: 0,
      deltaY: -100,
      deltaMode: 0,
      clientX: 300,
      clientY: 90,
      ctrlKey: false,
      metaKey: false,
    }
    expect(send('wheel', { ...wheel, ctrlKey: true }).defaultPrevented).toBe(true)
    send('wheel', wheel)
    expect(told).toEqual(['zoom 1.28 at 200 40', 'scroll 0 -100'])
  })

  it('are no longer heard once the surface is gone', () => {
    stop?.()
    pointer('down', 1, 200, 200)
    pointer('move', 1, 260, 200)
    expect(told).toEqual([])
  })
})
