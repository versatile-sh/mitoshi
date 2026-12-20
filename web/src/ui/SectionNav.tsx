import { useEffect, useRef, useState, type RefObject } from 'react'
import { scrollBehavior } from '../lib/motion'
import { SegmentHost } from './SegmentHost'
import { activeSection, atScrollEnd, scrollParent, spyMargin } from './sectionSpy'

export type SectionNavItem = { id: string; label: string }

export type SectionNavProps = {
  label: string
  items: SectionNavItem[]
}

const LOCK_MS = 700

const headingOf = (section: HTMLElement): HTMLElement | null =>
  section.querySelector<HTMLElement>('h1, h2, h3, h4, [data-section-heading]')

/** Scrolls the section into view under the sticky bar and moves focus to its heading. */
const jumpTo = (id: string): void => {
  const section = document.getElementById(id)
  if (!section) return
  section.scrollIntoView({ block: 'start', behavior: scrollBehavior() })
  const heading = headingOf(section)
  if (!heading) return
  if (!heading.hasAttribute('tabindex')) heading.tabIndex = -1
  heading.focus({ preventScroll: true })
}

const useSectionSpy = (bar: RefObject<HTMLElement | null>, ids: readonly string[]) => {
  const [active, setActive] = useState<string | undefined>(ids[0])
  const lockedUntil = useRef(0)
  const key = ids.join('\n')

  useEffect(
    function observeSections() {
      const nav = bar.current
      if (!nav || key === '') return undefined
      const order = key.split('\n')
      const scroller = scrollParent(nav)
      const visible = new Set<string>()
      let observer: IntersectionObserver | undefined
      const settle = () => {
        if (performance.now() < lockedUntil.current) return
        const end = scroller ? atScrollEnd(scroller) : false
        setActive((previous) => activeSection(order, visible, previous, end))
      }
      const connect = () => {
        observer?.disconnect()
        visible.clear()
        const root = scroller?.getBoundingClientRect()
        const barBottom = nav.getBoundingClientRect().bottom - (root?.top ?? 0)
        observer = new IntersectionObserver(
          (entries) => {
            for (const entry of entries) {
              if (entry.isIntersecting) visible.add(entry.target.id)
              else visible.delete(entry.target.id)
            }
            settle()
          },
          { root: scroller, rootMargin: spyMargin(barBottom, root?.height ?? innerHeight) },
        )
        for (const id of order) {
          const section = document.getElementById(id)
          if (section) observer.observe(section)
        }
      }
      connect()
      const resize = new ResizeObserver(connect)
      resize.observe(scroller ?? document.documentElement)
      const target: HTMLElement | Window = scroller ?? window
      target.addEventListener('scroll', settle, { passive: true })
      return () => {
        observer?.disconnect()
        resize.disconnect()
        target.removeEventListener('scroll', settle)
      }
    },
    [bar, key],
  )

  const pin = (id: string) => {
    lockedUntil.current = performance.now() + LOCK_MS
    setActive(id)
  }
  return { active, pin }
}

/**
 * The bar of a long page split in sections: it sticks to the top of the scrolling panel, a segment scrolls to its section and moves focus to the heading,
 * and the highlighted segment follows the section in view. A section is any element with the segment's `id` and the class `section-anchor`.
 */
export const SectionNav = ({ label, items }: SectionNavProps) => {
  const nav = useRef<HTMLElement>(null)
  const { active, pin } = useSectionSpy(
    nav,
    items.map((i) => i.id),
  )
  const index = Math.max(
    0,
    items.findIndex((i) => i.id === active),
  )
  const fit = Math.max(...items.map((i) => i.label.length))
  const choose = (id: string) => {
    pin(id)
    jumpTo(id)
  }
  return (
    <nav ref={nav} className="section-nav" aria-label={label}>
      <SegmentHost
        label={label}
        choices={items.map((i) => ({ value: i.id, label: i.label }))}
        value={items[index]?.id ?? ''}
        onSelect={choose}
      >
        <div
          className="segmented"
          style={{
            ['--seg-count' as string]: items.length,
            ['--seg-index' as string]: index,
            ['--seg-fit' as string]: `${fit}ch`,
          }}
        >
          <span className="segmented-thumb" aria-hidden />
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              className={item.id === active ? 'segmented-item is-active' : 'segmented-item'}
              aria-current={item.id === active ? 'location' : undefined}
              onClick={() => choose(item.id)}
            >
              <span>{item.label}</span>
            </button>
          ))}
        </div>
      </SegmentHost>
    </nav>
  )
}
