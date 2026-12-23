import { useEffect, useRef, type PointerEvent, type RefObject } from 'react'
import { scrollOf, thumbOf } from './pageScroll'

const TELLS = ['animationstart', 'animationcancel'] as const

/** The scrollbar of the page region, drawn over it: it takes no room, so nothing moves when a page starts or stops to scroll.
 * It reads the page only when the browser has just laid it out: after a change of size, while it scrolls, and when a page whose size stays starts or stops to scroll, which an animation bound to the scroll of the page tells. */
export const PageScrollbar = ({ of }: { of: RefObject<HTMLElement | null> }) => {
  const rail = useRef<HTMLDivElement>(null)
  const thumb = useRef<HTMLDivElement>(null)
  const grip = useRef<{ from: number; top: number } | null>(null)

  useEffect(
    function followTheScroll() {
      const box = of.current
      const bar = rail.current
      if (!box || !bar) return undefined
      let drawn = ''
      const draw = () => {
        const at = thumbOf(box.clientHeight, box.scrollHeight, box.scrollTop, bar.clientHeight)
        const next = at ? `${at.size} ${at.at}` : 'idle'
        if (next === drawn) return
        drawn = next
        bar.toggleAttribute('data-idle', at === null)
        if (!at || !thumb.current) return
        thumb.current.style.blockSize = `${at.size}px`
        thumb.current.style.transform = `translateY(${at.at}px)`
      }
      const sizes = new ResizeObserver(draw)
      const pages = new MutationObserver((seen) => {
        for (const { addedNodes, removedNodes } of seen) {
          for (const n of removedNodes) if (n instanceof Element) sizes.unobserve(n)
          for (const n of addedNodes) if (n instanceof Element) sizes.observe(n)
        }
      })
      sizes.observe(box)
      for (const child of box.children) sizes.observe(child)
      pages.observe(box, { childList: true })
      box.addEventListener('scroll', draw, { passive: true })
      for (const tells of TELLS) bar.addEventListener(tells, draw)
      return () => {
        box.removeEventListener('scroll', draw)
        for (const tells of TELLS) bar.removeEventListener(tells, draw)
        pages.disconnect()
        sizes.disconnect()
      }
    },
    [of],
  )

  const drag = (e: PointerEvent<HTMLDivElement>) => {
    const box = of.current
    if (!box || !grip.current || !rail.current || !thumb.current) return
    const moved = e.clientY - grip.current.from
    box.scrollTo({
      top:
        grip.current.top +
        scrollOf(
          moved,
          box.clientHeight,
          box.scrollHeight,
          rail.current.clientHeight,
          thumb.current.offsetHeight,
        ),
    })
  }
  const drop = () => {
    grip.current = null
  }

  return (
    <div ref={rail} className="page-rail" data-idle="" aria-hidden="true">
      <div
        ref={thumb}
        className="page-thumb"
        onPointerDown={(e) => {
          e.preventDefault()
          e.currentTarget.setPointerCapture(e.pointerId)
          grip.current = { from: e.clientY, top: of.current?.scrollTop ?? 0 }
        }}
        onPointerMove={drag}
        onPointerUp={drop}
        onPointerCancel={drop}
      />
    </div>
  )
}
