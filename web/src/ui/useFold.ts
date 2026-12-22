import { useEffect, useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'
import { glide, midway } from './glide'

type Frame = { side: HTMLElement; main: HTMLElement }

type Sizes = { side: number; left: number; window: number; tops: Map<HTMLElement, number> }

const frameOf = (box: HTMLElement | null): Frame | null => {
  const side = box?.querySelector<HTMLElement>(':scope > aside')
  const main = side?.nextElementSibling
  return side && main instanceof HTMLElement ? { side, main } : null
}

const sizesOf = ({ side, main }: Frame): Sizes => ({
  side: side.offsetWidth,
  left: main.offsetLeft,
  window: innerWidth,
  tops: new Map(
    Array.from(side.firstElementChild?.children ?? [])
      .filter((n): n is HTMLElement => n instanceof HTMLElement)
      .map((n) => [n, n.offsetTop]),
  ),
})

/** Slides the main part of a frame over its side when the side folds, and off it when it opens; both have their final layout from the first frame. `box` holds an `aside` and, right after it, the main part. */
export const useFold = (box: RefObject<HTMLElement | null>, on: unknown): void => {
  const was = useRef<Sizes | null>(null)
  const moving = useRef<Animation | null>(null)
  useLayoutEffect(
    function slideOver() {
      const before = was.current
      const frame = before && frameOf(box.current)
      if (!before || !frame || prefersReducedMotion()) return
      const now = sizesOf(frame)
      const from = before.left - now.left + midway(frame.main).x
      if (before.window !== now.window || before.left === 0 || Math.abs(from) < 1) return
      const { side, main } = frame
      moving.current?.cancel()
      side.style.inlineSize = `${Math.max(before.side, now.side)}px`
      main.setAttribute('data-sliding', '')
      for (const [el, top] of now.tops) {
        const y = (before.tops.get(el) ?? top) - top
        if (y !== 0) glide(el, { x: 0, y })
      }
      const slide = main.animate([{ transform: `translateX(${from}px)` }, { transform: 'none' }], {
        duration: MOTION.settle,
        easing: EASE.settle,
      })
      const rest = (): void => {
        if (moving.current !== slide) return
        moving.current = null
        side.style.removeProperty('inline-size')
        main.removeAttribute('data-sliding')
      }
      moving.current = slide
      slide.addEventListener('finish', rest)
    },
    [box, on],
  )
  useEffect(
    function rememberSizes() {
      const frame = frameOf(box.current)
      was.current = frame && sizesOf(frame)
    },
    [box, on],
  )
}
