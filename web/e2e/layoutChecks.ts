export type LayoutCheck =
  | 'page-hscroll'
  | 'page-vscroll'
  | 'frame-hscroll'
  | 'escapes-container'
  | 'sibling-overlap'
  | 'clipped-text'
  | 'clipped-content'
  | 'unreachable-content'
  | 'content-not-scrollable'
  | 'card-squeezed'
  | 'row-overlap'
  | 'ignore-without-reason'

export type LayoutViolation = {
  check: LayoutCheck
  selector: string
  text: string
  px: number
  detail: string
}

export type LayoutResult = {
  url: string
  viewport: { width: number; height: number }
  scanned: number
  violations: LayoutViolation[]
}

/**
 * Runs every layout-integrity check inside the page and returns the violations.
 * Self-contained: it is serialised into the page, so it must not reference anything outside its body.
 */
export const layoutChecks = (): LayoutResult => {
  const TOL = 1.5
  const CONTAINERS =
    '.cell, .panel-row, .stat, .badge, .btn, .empty, .page-head, td, th, [role="tab"], [class*="-card"], [class*="-panel"], [class*="-cell"], [class*="-chip"]'
  const IGNORE = '[data-layout-ignore], .cv-stage, .cv-viewport, .cv-minimap, svg *, .skip-link'
  const INTERACTIVE = 'a, button, input, select, textarea, [role="button"], [role="tab"], [role="option"]'
  const CARDS = '.cell, .stat, .empty, [class*="-card"], [class*="-panel"]'
  const ROWS =
    '.page-head, .cell-head, .stat-head, .topbar, .toolbar, .tabs, tr, li, [class*="-head"], [class*="-row"], [class*="-bar"]'
  const violations: LayoutViolation[] = []
  const seen = new Set<string>()

  const visible = (el: Element): boolean => {
    const r = el.getBoundingClientRect()
    if (r.width <= 0 || r.height <= 0) return false
    const cs = getComputedStyle(el)
    if (cs.display === 'none' || cs.visibility === 'hidden' || Number(cs.opacity) === 0) return false
    if (cs.clip === 'rect(0px, 0px, 0px, 0px)' || (r.width <= 1 && r.height <= 1)) return false
    return true
  }

  const path = (el: Element): string => {
    const parts: string[] = []
    let cur: Element | null = el
    for (let i = 0; cur && cur !== document.body && i < 4; i += 1) {
      const id = cur.id ? `#${cur.id}` : ''
      const cls = [...cur.classList]
        .slice(0, 2)
        .map((c) => `.${c}`)
        .join('')
      parts.unshift(`${cur.tagName.toLowerCase()}${id}${cls}`)
      cur = cur.parentElement
    }
    return parts.join(' > ')
  }

  const snippet = (el: Element): string => (el.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 48)

  const add = (check: LayoutCheck, el: Element, px: number, detail: string): void => {
    const key = `${check}|${path(el)}|${detail}`
    if (seen.has(key)) return
    seen.add(key)
    violations.push({ check, selector: path(el), text: snippet(el), px: Math.round(px * 10) / 10, detail })
  }

  const scrolls = (v: string): boolean => v === 'auto' || v === 'scroll'
  const clips = (v: string): boolean => v === 'hidden' || v === 'clip'

  const doc = document.documentElement
  if (doc.scrollWidth > doc.clientWidth + TOL)
    add('page-hscroll', doc, doc.scrollWidth - doc.clientWidth, 'html scrollWidth exceeds clientWidth')
  if (document.body.scrollWidth > document.body.clientWidth + TOL)
    add(
      'page-hscroll',
      document.body,
      document.body.scrollWidth - document.body.clientWidth,
      'body scrollWidth exceeds clientWidth',
    )
  if (doc.scrollHeight > window.innerHeight + TOL)
    add(
      'page-vscroll',
      doc,
      doc.scrollHeight - window.innerHeight,
      'the document scrolls: the frame must stay fixed and only the content region scroll',
    )

  for (const sel of ['.shell', '.shell-side', '.sidebar', '.shell-main', '.shell-top', '.shell-content']) {
    const el = document.querySelector(sel)
    if (el && el.scrollWidth > el.clientWidth + TOL)
      add('frame-hscroll', el, el.scrollWidth - el.clientWidth, `${sel} scrollWidth exceeds clientWidth`)
  }

  const all = [...document.body.querySelectorAll('*')].filter((el) => !el.matches(IGNORE) && visible(el))

  const scrollChain = (el: Element, stop: Element): { x: boolean; y: boolean } => {
    let x = false
    let y = false
    for (let cur: Element | null = el.parentElement; cur; cur = cur.parentElement) {
      const cs = getComputedStyle(cur)
      if (scrolls(cs.overflowX)) x = true
      if (scrolls(cs.overflowY)) y = true
      if (cur === stop) break
    }
    return { x, y }
  }

  for (const el of all) {
    const cs = getComputedStyle(el)
    if (cs.position === 'fixed' || cs.position === 'absolute') continue
    const host = el.parentElement?.closest(CONTAINERS)
    if (!host || host === el || !visible(host) || host.matches(IGNORE) || host.closest(IGNORE)) continue
    const hcs = getComputedStyle(host)
    if (hcs.position === 'fixed') continue
    const r = el.getBoundingClientRect()
    const h = host.getBoundingClientRect()
    const bl = parseFloat(hcs.borderLeftWidth) || 0
    const br = parseFloat(hcs.borderRightWidth) || 0
    const bt = parseFloat(hcs.borderTopWidth) || 0
    const bb = parseFloat(hcs.borderBottomWidth) || 0
    const sc = scrollChain(el, host)
    const hostScrolls = { x: scrolls(hcs.overflowX), y: scrolls(hcs.overflowY) }
    if (!sc.x && !hostScrolls.x) {
      const over = Math.max(h.left + bl - r.left, r.right - (h.right - br))
      if (over > TOL) add('escapes-container', el, over, `horizontally outside ${path(host)}`)
    }
    if (!sc.y && !hostScrolls.y) {
      const over = Math.max(h.top + bt - r.top, r.bottom - (h.bottom - bb))
      if (over > TOL) add('escapes-container', el, over, `vertically outside ${path(host)}`)
    }
  }

  const visibleSet = new Set<Element>(all)
  const textual = (el: Element): boolean => el.matches(INTERACTIVE) || (el.textContent ?? '').trim() !== ''
  const parents = new Set<Element>()
  for (const el of all) if (el.parentElement) parents.add(el.parentElement)
  for (const parent of parents) {
    const kids = [...parent.children]
      .filter((k) => {
        if (!visibleSet.has(k) || !textual(k)) return false
        const cs = getComputedStyle(k)
        return (
          cs.position !== 'absolute' &&
          cs.position !== 'fixed' &&
          cs.position !== 'sticky' &&
          cs.pointerEvents !== 'none' &&
          cs.display !== 'contents'
        )
      })
      .slice(0, 120)
    for (let i = 0; i < kids.length; i += 1) {
      const a = kids[i]
      if (!a) continue
      const ra = a.getBoundingClientRect()
      for (let j = i + 1; j < kids.length; j += 1) {
        const b = kids[j]
        if (!b) continue
        const rb = b.getBoundingClientRect()
        const w = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left)
        const hgt = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top)
        if (w > 1 && hgt > 1)
          add(
            'sibling-overlap',
            a,
            Math.min(w, hgt),
            `overlaps sibling ${path(b)} by ${Math.round(w)}x${Math.round(hgt)}px`,
          )
      }
    }
  }

  for (const el of all) {
    if (el.matches('input, textarea, select, html, body')) continue
    const cs = getComputedStyle(el)
    if (cs.display === 'inline') continue
    const clamp = cs.getPropertyValue('-webkit-line-clamp')
    if (clamp && clamp !== 'none') continue
    const ellipsis = cs.textOverflow === 'ellipsis'
    const ownText = [...el.childNodes].some(
      (n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? '').trim() !== '',
    )
    if (clips(cs.overflowX) && el.scrollWidth > el.clientWidth + TOL && !ellipsis)
      add(
        ownText ? 'clipped-text' : 'clipped-content',
        el,
        el.scrollWidth - el.clientWidth,
        'horizontal content is cut off without an ellipsis',
      )
    if (clips(cs.overflowY) && el.scrollHeight > el.clientHeight + TOL)
      add(
        ownText ? 'clipped-text' : 'clipped-content',
        el,
        el.scrollHeight - el.clientHeight,
        'vertical content is cut off',
      )
    if (
      ellipsis &&
      ownText &&
      cs.whiteSpace !== 'nowrap' &&
      el.scrollHeight > el.clientHeight + TOL &&
      clips(cs.overflowY)
    )
      add('clipped-text', el, el.scrollHeight - el.clientHeight, 'wrapped text is cut off vertically')
  }

  for (const el of document.querySelectorAll('[data-layout-ignore]'))
    if ((el.getAttribute('data-layout-ignore') ?? '').trim().length < 8)
      add(
        'ignore-without-reason',
        el,
        0,
        'data-layout-ignore must carry the reason, for example data-layout-ignore="canvas viewport pans its own content"',
      )

  for (const el of all) {
    if (!el.matches(CARDS) || el.matches('input, textarea, select, html, body')) continue
    const cs = getComputedStyle(el)
    if (cs.position === 'fixed' || cs.display === 'inline' || cs.display === 'contents') continue
    if (cs.overflowY !== 'visible') continue
    if (el.scrollHeight > el.clientHeight + 1)
      add(
        'card-squeezed',
        el,
        el.scrollHeight - el.clientHeight,
        'the card is shorter than its content, which spills over what follows',
      )
  }

  const leafText = (el: Element): boolean =>
    el.matches(INTERACTIVE) ||
    [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? '').trim() !== '')
  for (const row of document.body.querySelectorAll(ROWS)) {
    if (!visibleSet.has(row)) continue
    const parts = [...row.querySelectorAll('*')]
      .filter((el) => {
        if (!visibleSet.has(el) || !leafText(el)) return false
        const cs = getComputedStyle(el)
        return cs.position !== 'fixed' && cs.pointerEvents !== 'none' && cs.display !== 'contents'
      })
      .slice(0, 80)
    for (let i = 0; i < parts.length; i += 1) {
      const a = parts[i]
      if (!a) continue
      const ra = a.getBoundingClientRect()
      for (let j = i + 1; j < parts.length; j += 1) {
        const b = parts[j]
        if (!b || a.contains(b) || b.contains(a)) continue
        const rb = b.getBoundingClientRect()
        const w = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left)
        const hgt = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top)
        if (w > 1 && hgt > 1)
          add(
            'row-overlap',
            a,
            Math.min(w, hgt),
            `overlaps ${path(b)} by ${Math.round(w)}x${Math.round(hgt)}px inside ${path(row)}`,
          )
      }
    }
  }

  const content = document.querySelector<HTMLElement>('#content, .shell-content')
  if (content) {
    const ccs = getComputedStyle(content)
    const overflowing = content.scrollHeight > content.clientHeight + TOL
    if (overflowing && !scrolls(ccs.overflowY))
      add(
        'content-not-scrollable',
        content,
        content.scrollHeight - content.clientHeight,
        `content region overflows but overflow-y is ${ccs.overflowY}`,
      )
    if (content.scrollWidth > content.clientWidth + TOL)
      add(
        'frame-hscroll',
        content,
        content.scrollWidth - content.clientWidth,
        'content region scrollWidth exceeds clientWidth',
      )
    const previous = content.scrollTop
    content.scrollTop = content.scrollHeight
    const cr = content.getBoundingClientRect()
    const reached = content.scrollTop + content.clientHeight
    if (overflowing && reached < content.scrollHeight - TOL)
      add(
        'unreachable-content',
        content,
        content.scrollHeight - reached,
        'the content region cannot scroll to its end',
      )
    let low = 0
    let lowEl: Element | null = null
    for (const el of all) {
      if (!content.contains(el) || el === content) continue
      const cs = getComputedStyle(el)
      if (cs.position === 'fixed') continue
      let nested = false
      for (let cur: Element | null = el.parentElement; cur && cur !== content; cur = cur.parentElement) {
        const pcs = getComputedStyle(cur)
        if (scrolls(pcs.overflowY) || clips(pcs.overflowY) || pcs.position === 'fixed') {
          nested = true
          break
        }
      }
      if (nested) continue
      const bottom = el.getBoundingClientRect().bottom - cr.bottom
      if (bottom > low) {
        low = bottom
        lowEl = el
      }
    }
    if (lowEl && low > TOL)
      add(
        'unreachable-content',
        lowEl,
        low,
        'ends below the visible content region after scrolling to the end',
      )
    content.scrollTop = previous
  }

  return {
    url: location.href,
    viewport: { width: window.innerWidth, height: window.innerHeight },
    scanned: all.length,
    violations,
  }
}
