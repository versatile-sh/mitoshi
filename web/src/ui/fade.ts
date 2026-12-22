import { useEffectEvent, useLayoutEffect, useRef } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'

/** Fades content in; it is there, readable and clickable, from the first frame, and nothing is measured for it. */
export const fadeIn = (el: Element): void => {
  if (prefersReducedMotion() || typeof el.animate !== 'function') return
  el.animate([{ opacity: 0 }, { opacity: 1 }], { duration: MOTION.fast, easing: EASE.settle })
}

/** Fades in what a switch shows whenever `on` changes, never the first time. */
export const useFade = (on: unknown, find: () => Element | null | undefined): void => {
  const was = useRef(on)
  const show = useEffectEvent(() => {
    const el = find()
    if (el) fadeIn(el)
  })
  useLayoutEffect(
    function fadeWhatCame() {
      if (Object.is(was.current, on)) return
      was.current = on
      show()
    },
    [on],
  )
}

/** A ref for a placeholder: what React puts in its place fades in, and what stood beside it stays as it is. */
export const placeholder = (el: HTMLElement | null): (() => void) | undefined => {
  if (!el) return undefined
  return () => {
    const box = el.parentElement
    if (!box) return
    const stood = new Set(box.children)
    queueMicrotask(() => {
      if (box.isConnected) for (const n of box.children) if (!stood.has(n)) fadeIn(n)
    })
  }
}
