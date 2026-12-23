import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'
import { fadeIn } from './fade'
import { glideUnder } from './glide'

export type CollapseProps = { open: boolean; id?: string; appear?: boolean; children: ReactNode }

const OUT = ['position', 'inset-inline', 'visibility', 'overflow'] as const

const fadeOut = (el: HTMLElement): (() => void) => {
  el.style.cssText = 'position: absolute; inset-inline: 0; visibility: visible; overflow: visible'
  const gone = el.animate([{ opacity: 1 }, { opacity: 0 }], {
    duration: MOTION.out,
    easing: EASE.settle,
    fill: 'forwards',
  })
  const end = (): void => {
    for (const p of OUT) el.style.removeProperty(p)
    gone.cancel()
  }
  gone.addEventListener('finish', end)
  return end
}

/** Opens and closes a block at once and fades what it holds, while what stands under it glides; closed content stays mounted but inert. */
export const Collapse = ({ open, id, appear = false, children }: CollapseProps) => {
  const outer = useRef<HTMLDivElement>(null)
  const inner = useRef<HTMLDivElement>(null)
  const was = useRef(open && !appear)
  useLayoutEffect(
    function fadeContent() {
      const box = outer.current
      const el = inner.current
      if (!box || !el || was.current === open) return undefined
      was.current = open
      if (prefersReducedMotion() || typeof el.animate !== 'function') return undefined
      if (open) {
        glideUnder(box, box.offsetHeight)
        fadeIn(el)
        return undefined
      }
      const end = fadeOut(el)
      glideUnder(box, -el.offsetHeight)
      return end
    },
    [open],
  )
  return (
    <div ref={outer} className="collapse" data-open={open} id={id} {...(appear ? { 'data-appear': '' } : {})}>
      <div ref={inner} className="collapse-inner" inert={!open}>
        {children}
      </div>
    </div>
  )
}
