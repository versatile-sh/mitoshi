import { useEffect, useRef, type PointerEvent, type RefObject } from 'react'
import { scrollOf, thumbOf } from './pageScroll'

/** The scrollbar of the page region, drawn over it: it takes no room, so nothing moves when a page starts or stops to scroll. */
export const PageScrollbar = ({ of }: { of: RefObject<HTMLElement | null> }) => {
  const rail = useRef<HTMLDivElement>(null)
  const thumb = useRef<HTMLDivElement>(null)
  const grip = useRef<{ from: number; top: number } | null>(null)

  useEffect(
    function followTheScroll() {
      const box = of.current
      if (!box) return undefined
      let frame = 0
      const draw = () => {
        frame = 0
        const at = thumbOf(box.clientHeight, box.scrollHeight, box.scrollTop, rail.current?.clientHeight ?? 0)
        rail.current?.toggleAttribute('data-idle', at === null)
        if (!at || !thumb.current) return
        thumb.current.style.blockSize = `${at.size}px`
        thumb.current.style.transform = `translateY(${at.at}px)`
      }
      const ask = () => {
        if (frame === 0) frame = requestAnimationFrame(draw)
      }
      const sizes = new ResizeObserver(ask)
      const watch = () => {
        sizes.disconnect()
        sizes.observe(box)
        for (const child of box.children) sizes.observe(child)
        ask()
      }
      const content = new MutationObserver((seen) => {
        if (seen.some((m) => m.target === box)) watch()
        else ask()
      })
      content.observe(box, {
        childList: true,
        subtree: true,
        characterData: true,
        attributes: true,
        attributeFilter: ['class', 'hidden', 'open'],
      })
      box.addEventListener('scroll', ask, { passive: true })
      box.addEventListener('transitionend', ask)
      box.addEventListener('load', ask, true)
      watch()
      return () => {
        cancelAnimationFrame(frame)
        box.removeEventListener('scroll', ask)
        box.removeEventListener('transitionend', ask)
        box.removeEventListener('load', ask, true)
        content.disconnect()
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
