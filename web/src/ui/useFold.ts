import { useEffect, useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'
import { midway } from './glide'

type Frame = { main: HTMLElement; cards: HTMLElement[] }

type Sizes = { left: number; window: number; widths: Map<HTMLElement, number> }

const frameOf = (box: HTMLElement | null): Frame | null => {
  const side = box?.querySelector<HTMLElement>(':scope > aside')
  const main = side?.nextElementSibling
  return side && main instanceof HTMLElement
    ? { main, cards: Array.from(side.querySelectorAll<HTMLElement>('[data-fold]')) }
    : null
}

const sizesOf = ({ main, cards }: Frame): Sizes => ({
  left: main.offsetLeft,
  window: innerWidth,
  widths: new Map(cards.map((c) => [c, c.offsetWidth])),
})

/** Folds the side of a frame: its cards (`data-fold`) change width while the main part glides along their edge. `box` holds an `aside` and, right after it, the main part. */
export const useFold = (box: RefObject<HTMLElement | null>, on: unknown): void => {
  const was = useRef<Sizes | null>(null)
  const moving = useRef<Animation[]>([])
  useLayoutEffect(
    function foldSide() {
      const before = was.current
      const frame = before && frameOf(box.current)
      if (!before || !frame || prefersReducedMotion()) return
      const running = moving.current.some((a) => a.playState === 'running')
      const held = midway(frame.main).x
      const shown = new Map(frame.cards.map((c) => [c, c.offsetWidth]))
      for (const a of moving.current) a.cancel()
      const now = sizesOf(frame)
      const from = before.left - now.left + held
      if (before.window !== now.window || before.left === 0 || Math.abs(from) < 1) return
      const pace = { duration: MOTION.settle, easing: EASE.settle }
      const widths = running ? shown : before.widths
      moving.current = [
        frame.main.animate([{ transform: `translateX(${from}px)` }, { transform: 'none' }], pace),
        ...frame.cards.map((c) => {
          const end = now.widths.get(c) ?? c.offsetWidth
          return c.animate([{ inlineSize: `${widths.get(c) ?? end}px` }, { inlineSize: `${end}px` }], pace)
        }),
      ]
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
