import { useLayoutEffect, useState, type RefObject } from 'react'
import { flushSync } from 'react-dom'

/** The inside of the frame of a log and the type it is set in, in pixels: what its rows are laid out with. */
export type FrameSize = { w: number; h: number; fontPx: number; lineH: number; rem: number }

const UNKNOWN: FrameSize = { w: 0, h: 560, fontPx: 12, lineH: 20, rem: 16 }

const seen = new Map<string, FrameSize>()

const same = (a: FrameSize, b: FrameSize): boolean =>
  a.w === b.w && a.h === b.h && a.fontPx === b.fontPx && a.lineH === b.lineH && a.rem === b.rem

const sizeOf = (el: Element): FrameSize => {
  const type = getComputedStyle(el)
  return {
    w: el.clientWidth,
    h: el.clientHeight,
    fontPx: parseFloat(type.fontSize) || UNKNOWN.fontPx,
    lineH: parseFloat(type.lineHeight) || UNKNOWN.lineH,
    rem: parseFloat(getComputedStyle(document.documentElement).fontSize) || UNKNOWN.rem,
  }
}

/** Follows the size of a frame. It starts with the size that the last frame of the same `kind` had, so that a log opens with its rows in place instead of being laid out twice. */
export const useFrameSize = (frame: RefObject<HTMLElement | null>, kind: string): FrameSize => {
  const [size, setSize] = useState(() => seen.get(kind) ?? UNKNOWN)
  useLayoutEffect(
    function followTheFrame() {
      const el = frame.current
      if (!el) return undefined
      const watch = new ResizeObserver(() => {
        const now = sizeOf(el)
        if (now.w === 0) return
        seen.set(kind, now)
        flushSync(() => setSize((was) => (same(was, now) ? was : now)))
      })
      watch.observe(el)
      return () => watch.disconnect()
    },
    [frame, kind],
  )
  return size
}
