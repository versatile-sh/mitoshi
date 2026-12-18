import { fitTransform, type Bounds, type Size, type Transform } from './viewport'

export type ViewState = { t: Transform; moving: boolean }

export type ViewportStore = {
  snapshot: () => ViewState
  subscribe: (cb: () => void) => () => void
  current: () => Transform
  size: () => Size
  update: (fn: (t: Transform) => Transform, glide?: boolean) => void
  fit: () => void
  setBounds: (b: Bounds) => void
  setSize: (s: Size) => void
  attach: (world: HTMLElement | null) => void
  dispose: () => void
}

const GLIDE_MS = 320
const SETTLE_MS = 160

const cssOf = (t: Transform): string => `translate3d(${t.x}px, ${t.y}px, 0) scale(${t.k})`

const same = (a: Transform, b: Transform): boolean => a.x === b.x && a.y === b.y && a.k === b.k

/** A transform held outside React, written straight to the world layer and coalesced per frame. */
export const createViewportStore = (): ViewportStore => {
  let bounds: Bounds = { width: 1, height: 1 }
  let size: Size = { w: 0, h: 0 }
  let manual: Transform | null = null
  let world: HTMLElement | null = null
  let state: ViewState = { t: fitTransform(bounds, size), moving: false }
  let frame = 0
  let glideTimer: ReturnType<typeof setTimeout> | undefined
  let settleTimer: ReturnType<typeof setTimeout> | undefined
  const listeners = new Set<() => void>()

  const effective = (): Transform => manual ?? fitTransform(bounds, size)

  const notify = () => {
    for (const l of listeners) l()
  }

  const write = () => {
    if (world) world.style.transform = cssOf(state.t)
  }

  const paint = () => {
    frame = 0
    write()
    notify()
  }

  const settle = () => {
    settleTimer = undefined
    if (world) delete world.dataset['moving']
    if (state.moving) {
      state = { t: state.t, moving: false }
      notify()
    }
  }

  const arm = () => {
    if (world) world.dataset['moving'] = ''
    clearTimeout(settleTimer)
    settleTimer = setTimeout(settle, SETTLE_MS)
  }

  const commit = (glide: boolean, direct: boolean) => {
    const t = effective()
    if (same(t, state.t)) return
    state = { t, moving: direct ? true : state.moving }
    arm()
    if (glide && world) {
      world.dataset['glide'] = ''
      clearTimeout(glideTimer)
      glideTimer = setTimeout(() => {
        if (world) delete world.dataset['glide']
      }, GLIDE_MS)
      if (frame !== 0) {
        cancelAnimationFrame(frame)
        frame = 0
      }
      write()
      notify()
      return
    }
    if (frame === 0) frame = requestAnimationFrame(paint)
  }

  return {
    snapshot: () => state,
    subscribe: (cb) => {
      listeners.add(cb)
      return () => {
        listeners.delete(cb)
      }
    },
    current: () => state.t,
    size: () => size,
    update: (fn, glide = false) => {
      manual = fn(effective())
      commit(glide, !glide)
    },
    fit: () => {
      manual = null
      commit(true, false)
    },
    setBounds: (b) => {
      if (b.width === bounds.width && b.height === bounds.height) return
      bounds = b
      if (manual === null) commit(size.w > 0, false)
    },
    setSize: (s) => {
      if (s.w === size.w && s.h === size.h) return
      size = s
      if (manual === null) commit(false, false)
    },
    attach: (el) => {
      world = el
      if (el) el.style.transform = cssOf(state.t)
    },
    dispose: () => {
      if (frame !== 0) cancelAnimationFrame(frame)
      frame = 0
      clearTimeout(glideTimer)
      clearTimeout(settleTimer)
      listeners.clear()
    },
  }
}
