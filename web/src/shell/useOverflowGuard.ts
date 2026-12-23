import { useEffect } from 'react'
import { onPlace } from '../app/address'

const SETTLE_MS = 300
const MAX_REPORTED = 4

const nameOf = (el: Element): string =>
  `${el.tagName.toLowerCase()}.${(el.getAttribute('class') ?? '').split(' ')[0] ?? ''}`

const overflowOf = (el: Element | null, name: string): string[] => {
  if (!el) return []
  const out: string[] = []
  if (el.scrollWidth > el.clientWidth)
    out.push(`${name} scrolls sideways (${el.scrollWidth} > ${el.clientWidth})`)
  return out
}

const widest = (root: HTMLElement): string => {
  let found = ''
  let max = root.clientWidth
  for (const el of root.querySelectorAll('*')) {
    const r = el.getBoundingClientRect()
    if (r.right > max + 1) {
      max = r.right
      found = nameOf(el)
    }
  }
  return found
}

const isScroller = (el: Element): boolean => {
  const { overflowX } = getComputedStyle(el)
  return overflowX === 'auto' || overflowX === 'scroll'
}

const isClipped = (el: Element, stop: Element): boolean => {
  for (let up = el.parentElement; up && up !== stop; up = up.parentElement) {
    if (isScroller(up)) return true
  }
  return false
}

const leaks = (cell: Element): string[] => {
  const out: string[] = []
  const edge = cell.getBoundingClientRect().right
  for (const el of cell.querySelectorAll('*')) {
    if (el instanceof SVGElement && !(el instanceof SVGSVGElement)) continue
    const style = getComputedStyle(el)
    if (style.position === 'fixed' || isScroller(el) || isClipped(el, cell)) continue
    const poking = el.getBoundingClientRect().right > edge + 1
    const clipped =
      el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 1 && style.textOverflow !== 'ellipsis'
    if (poking || clipped) out.push(`${nameOf(el)} ${poking ? 'leaves its cell' : 'is clipped'}`)
    if (out.length >= MAX_REPORTED) break
  }
  return out
}

const cellIssues = (): string[] => {
  const out: string[] = []
  for (const cell of document.querySelectorAll('.cell, .repo-card')) {
    for (const issue of leaks(cell)) {
      out.push(`${issue} in ${nameOf(cell)}`)
      if (out.length >= MAX_REPORTED) return out
    }
  }
  return out
}

/** In development, warns once per change when the document, the content region or a panel overflows. */
export const useOverflowGuard = (): void => {
  useEffect(() => {
    if (!import.meta.env.DEV) return () => {}
    let timer: ReturnType<typeof setTimeout> | undefined
    let last = ''
    const check = () => {
      const doc = document.scrollingElement
      const content = document.getElementById('content')
      const issues = [
        ...overflowOf(doc, 'document'),
        ...(doc && doc.scrollHeight > doc.clientHeight
          ? [`document scrolls down (${doc.scrollHeight} > ${doc.clientHeight})`]
          : []),
        ...overflowOf(content, 'content'),
        ...overflowOf(document.querySelector('.sidebar'), 'sidebar'),
        ...cellIssues(),
      ]
      const key = issues.join('|')
      if (key === last) return
      last = key
      if (issues.length > 0) {
        const culprit = content ? widest(content) : ''
        console.warn(`[layout] ${issues.join('; ')}${culprit ? `; widest ${culprit}` : ''}`)
      }
    }
    const later = () => {
      clearTimeout(timer)
      timer = setTimeout(check, SETTLE_MS)
    }
    const resize = new ResizeObserver(later)
    resize.observe(document.body)
    const mutate = new MutationObserver(later)
    mutate.observe(document.body, { childList: true, subtree: true })
    const unhear = onPlace(later)
    later()
    return () => {
      clearTimeout(timer)
      unhear()
      resize.disconnect()
      mutate.disconnect()
    }
  }, [])
}
