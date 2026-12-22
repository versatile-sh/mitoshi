import { useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../../motion'

const LEAST = 0.01

/** A share of a track as it is drawn: nothing for zero, and for the smallest value above it a bar that still shows. */
export const seenShare = (share: number): number => (share > 0 ? Math.max(LEAST, share) : 0)

/** Lets a bar grow in from its start once, when it first stands on the page; a row that moves later keeps its bar as it is. */
export const useGrow = (): RefObject<HTMLSpanElement | null> => {
  const bar = useRef<HTMLSpanElement>(null)
  useLayoutEffect(function growOnce() {
    if (prefersReducedMotion()) return
    bar.current?.animate?.([{ transform: 'translateX(-100%)' }, {}], {
      duration: MOTION.morph,
      easing: EASE.settle,
    })
  }, [])
  return bar
}
