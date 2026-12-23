export type LayoutCheck =
  | 'page-hscroll'
  | 'page-vscroll'
  | 'frame-hscroll'
  | 'escapes-container'
  | 'sibling-overlap'
  | 'clipped-text'
  | 'cut-with-room'
  | 'clipped-content'
  | 'unreachable-content'
  | 'content-not-scrollable'
  | 'card-squeezed'
  | 'unbounded-panel'
  | 'bottom-gap'
  | 'double-scroll'
  | 'phantom-scrollbar'
  | 'prose-hscroll'
  | 'row-overlap'
  | 'covered-readout'
  | 'menu-off-title'
  | 'uneven-sides'
  | 'stuck-head'
  | 'empty-band'
  | 'row-height-mismatch'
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
  const MENU_OFF = 4
  const SIDES_OFF = 2
  const CUT = 6
  const ROOM = 48
  const CONTAINERS =
    '.cell, .panel-row, .stat, .badge, .btn, .empty, .page-head, td, th, [role="tab"], [class*="-card"], [class*="-panel"], [class*="-cell"], [class*="-chip"]'
  const MOVED_BY_HAND = '.cv-stage'
  const IGNORE = `[data-layout-ignore], ${MOVED_BY_HAND}, svg *, .skip-link`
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
    if (cs.clip === 'rect(0px, 0px, 0px, 0px)' || cs.clipPath === 'inset(50%)') return false
    if (r.width <= 1 && r.height <= 1) return false
    return el.checkVisibility({
      contentVisibilityAuto: true,
      opacityProperty: true,
      visibilityProperty: true,
    })
  }

  type Box = { left: number; top: number; right: number; bottom: number }

  const lineBoxes = (el: Element): Box[] => {
    const boxes: Box[] = [...el.getClientRects()]
      .filter((r) => r.width > 0 && r.height > 0)
      .map((r) => ({ left: r.left, top: r.top, right: r.right, bottom: r.bottom }))
    for (let cur = el.parentElement; cur && cur !== document.documentElement; cur = cur.parentElement) {
      const cs = getComputedStyle(cur)
      if (cs.overflowX === 'visible' && cs.overflowY === 'visible') continue
      const c = cur.getBoundingClientRect()
      const clip: Box = {
        left: c.left + (parseFloat(cs.borderLeftWidth) || 0),
        top: c.top + (parseFloat(cs.borderTopWidth) || 0),
        right: c.right - (parseFloat(cs.borderRightWidth) || 0),
        bottom: c.bottom - (parseFloat(cs.borderBottomWidth) || 0),
      }
      for (let i = boxes.length - 1; i >= 0; i -= 1) {
        const b = boxes[i]
        if (!b) continue
        const next: Box = {
          left: cs.overflowX === 'visible' ? b.left : Math.max(b.left, clip.left),
          right: cs.overflowX === 'visible' ? b.right : Math.min(b.right, clip.right),
          top: cs.overflowY === 'visible' ? b.top : Math.max(b.top, clip.top),
          bottom: cs.overflowY === 'visible' ? b.bottom : Math.min(b.bottom, clip.bottom),
        }
        if (next.right - next.left <= 0 || next.bottom - next.top <= 0) boxes.splice(i, 1)
        else boxes[i] = next
      }
    }
    return boxes
  }

  const overlapOf = (a: Box[], b: Box[]): { w: number; h: number } | null => {
    let best: { w: number; h: number } | null = null
    for (const x of a)
      for (const y of b) {
        const w = Math.min(x.right, y.right) - Math.max(x.left, y.left)
        const h = Math.min(x.bottom, y.bottom) - Math.max(x.top, y.top)
        if (w > 1 && h > 1 && (!best || Math.min(w, h) > Math.min(best.w, best.h))) best = { w, h }
      }
    return best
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

  const all = [...document.body.querySelectorAll('*')].filter((el) => !el.matches(IGNORE) && visible(el))
  const visibleSet = new Set<Element>(all)

  const shownOverflow = (el: Element): { x: number; y: number } => {
    const r = el.getBoundingClientRect()
    const cs = getComputedStyle(el)
    const borderLeft = parseFloat(cs.borderLeftWidth) || 0
    const borderRight = parseFloat(cs.borderRightWidth) || 0
    const outer = el instanceof HTMLElement ? el.offsetWidth : r.width
    const gutter = Math.max(0, outer - el.clientWidth - borderLeft - borderRight)
    const bothEdges = cs.getPropertyValue('scrollbar-gutter').includes('both-edges')
    const leadingGutter = bothEdges ? gutter / 2 : cs.direction === 'rtl' ? gutter : 0
    const scale = outer > 0 ? r.width / outer : 1
    const right = r.left + (borderLeft + leadingGutter + el.clientWidth) * scale
    const bottom = r.top + ((parseFloat(cs.borderTopWidth) || 0) + el.clientHeight) * scale
    let x = 0
    let y = 0
    for (const d of el.querySelectorAll('*')) {
      if (!visibleSet.has(d) || getComputedStyle(d).position === 'fixed') continue
      let inner = false
      for (let cur = d.parentElement; cur && cur !== el; cur = cur.parentElement) {
        const ccs = getComputedStyle(cur)
        if (ccs.overflowX !== 'visible' || ccs.overflowY !== 'visible') {
          inner = true
          break
        }
      }
      if (inner) continue
      const dr = d.getBoundingClientRect()
      if (dr.top >= bottom - TOL && d.closest('[inert]')) continue
      x = Math.max(x, dr.right - right)
      y = Math.max(y, dr.bottom - bottom)
    }
    return { x, y }
  }

  for (const sel of ['.shell', '.shell-side', '.sidebar', '.shell-main', '.shell-top', '.shell-content']) {
    const el = document.querySelector(sel)
    if (!el) continue
    const over = shownOverflow(el).x
    if (over > TOL) add('frame-hscroll', el, over, `${sel} shown content exceeds clientWidth`)
  }

  const scrollChain = (el: Element, stop: Element): { x: boolean; y: boolean } => {
    let x = false
    let y = false
    for (let cur: Element | null = el.parentElement; cur; cur = cur.parentElement) {
      const cs = getComputedStyle(cur)
      const moves = cur.matches(MOVED_BY_HAND)
      if (moves || scrolls(cs.overflowX)) x = true
      if (moves || scrolls(cs.overflowY)) y = true
      if (cur === stop) break
    }
    return { x, y }
  }

  const liesOver = (el: Element, host: Element): boolean => {
    for (let cur = el.parentElement; cur && cur !== host; cur = cur.parentElement)
      if (getComputedStyle(cur).position === 'fixed') return true
    return false
  }

  const isClamped = (el: Element): boolean => {
    const clamp = getComputedStyle(el).getPropertyValue('-webkit-line-clamp')
    return clamp !== '' && clamp !== 'none'
  }

  const inClamp = (el: Element, host: Element): boolean => {
    for (let cur = el.parentElement; cur && cur !== host; cur = cur.parentElement)
      if (isClamped(cur)) return true
    return false
  }

  for (const el of all) {
    const cs = getComputedStyle(el)
    if (cs.position === 'fixed' || cs.position === 'absolute') continue
    const host = el.parentElement?.closest(CONTAINERS)
    if (!host || host === el || !visible(host) || host.matches(IGNORE) || host.closest(IGNORE)) continue
    if (liesOver(el, host)) continue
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
    if (!sc.y && !hostScrolls.y && !inClamp(el, host)) {
      const over = Math.max(h.top + bt - r.top, r.bottom - (h.bottom - bb))
      if (over > TOL) add('escapes-container', el, over, `vertically outside ${path(host)}`)
    }
  }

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
      const ra = lineBoxes(a)
      for (let j = i + 1; j < kids.length; j += 1) {
        const b = kids[j]
        if (!b) continue
        const o = overlapOf(ra, lineBoxes(b))
        if (o)
          add(
            'sibling-overlap',
            a,
            Math.min(o.w, o.h),
            `overlaps sibling ${path(b)} by ${Math.round(o.w)}x${Math.round(o.h)}px`,
          )
      }
    }
  }

  for (const el of all) {
    if (el.matches('input, textarea, select, html, body, .visually-hidden')) continue
    const cs = getComputedStyle(el)
    if (cs.display === 'inline') continue
    if (isClamped(el)) continue
    const ellipsis = cs.textOverflow === 'ellipsis'
    const ownText = [...el.childNodes].some(
      (n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? '').trim() !== '',
    )
    const shown = ownText ? null : shownOverflow(el)
    const overX = shown ? shown.x : el.scrollWidth - el.clientWidth
    const overY = shown ? shown.y : el.scrollHeight - el.clientHeight
    if (clips(cs.overflowX) && overX > TOL && !ellipsis)
      add(
        ownText ? 'clipped-text' : 'clipped-content',
        el,
        overX,
        'horizontal content is cut off without an ellipsis',
      )
    if (clips(cs.overflowY) && overY > TOL)
      add(ownText ? 'clipped-text' : 'clipped-content', el, overY, 'vertical content is cut off')
    if (
      ellipsis &&
      ownText &&
      cs.whiteSpace !== 'nowrap' &&
      el.scrollHeight > el.clientHeight + TOL &&
      clips(cs.overflowY)
    )
      add('clipped-text', el, el.scrollHeight - el.clientHeight, 'wrapped text is cut off vertically')
  }

  type Ink = { left: number; right: number; top: number; bottom: number; of: Element }

  const cutBy = (el: Element): number => {
    const cs = getComputedStyle(el)
    return cs.textOverflow === 'ellipsis' && clips(cs.overflowX) ? el.scrollWidth - el.clientWidth : 0
  }
  const inkOf = (root: Element): Ink[] => {
    const ink: Ink[] = []
    for (const el of [root, ...root.querySelectorAll('*')]) {
      if (!visible(el) || el.closest('.visually-hidden')) continue
      if (el.matches('svg, img, canvas, input, button, meter, progress, [role="img"]')) {
        const { left, right, top, bottom } = el.getBoundingClientRect()
        ink.push({ left, right, top, bottom, of: el })
      }
      for (const node of el.childNodes) {
        if (node.nodeType !== Node.TEXT_NODE || !(node.textContent ?? '').trim()) continue
        const range = document.createRange()
        range.selectNodeContents(node)
        for (const { left, right, top, bottom } of range.getClientRects())
          if (right > left) ink.push({ left, right, top, bottom, of: el })
      }
    }
    return ink
  }
  const padOf = (el: Element, side: 'paddingLeft' | 'paddingRight'): number =>
    parseFloat(getComputedStyle(el)[side]) || 0
  const isFolded = (tr: HTMLTableRowElement): boolean => {
    const cells = [...tr.cells].filter(visible).map((cell) => cell.getBoundingClientRect())
    return cells.some((a) => cells.some((b) => a.bottom <= b.top + TOL))
  }
  const placedIn = (el: Element, row: Element): boolean => {
    for (let at: Element | null = el; at && at !== row; at = at.parentElement)
      if (/absolute|fixed/.test(getComputedStyle(at).position)) return true
    return false
  }

  for (const table of document.querySelectorAll('table')) {
    if (!visibleSet.has(table)) continue
    const rows = [...table.querySelectorAll('tr')]
      .filter((tr) => visibleSet.has(tr) && [...tr.cells].every((cell) => cell.colSpan === 1))
      .slice(0, 60)
      .filter((tr) => !isFolded(tr))
    const width = Math.max(0, ...rows.map((tr) => tr.cells.length))
    const columns = Array.from({ length: width }, () => ({ cut: 0, free: Infinity, of: table as Element }))
    for (const tr of rows)
      for (const [i, cell] of [...tr.cells].entries()) {
        const column = columns[i]
        if (!column || tr.cells.length !== width) continue
        if (!visible(cell)) {
          column.free = 0
          continue
        }
        for (const el of [cell, ...cell.querySelectorAll('*')])
          if (visibleSet.has(el) && cutBy(el) > column.cut) Object.assign(column, { cut: cutBy(el), of: el })
        const ink = inkOf(cell)
        const inside = cell.clientWidth - padOf(cell, 'paddingLeft') - padOf(cell, 'paddingRight')
        const used = ink.length
          ? Math.max(...ink.map((k) => k.right)) - Math.min(...ink.map((k) => k.left))
          : 0
        column.free = Math.min(column.free, Math.max(0, inside - used - 8))
      }
    const free = columns.reduce((sum, c) => sum + (c.cut || c.free === Infinity ? 0 : c.free), 0)
    for (const column of columns)
      if (column.cut > CUT && free > ROOM)
        add(
          'cut-with-room',
          column.of,
          column.cut,
          `${Math.round(column.cut)}px of a text are cut off while the other columns of its table keep ${Math.round(free)}px empty`,
        )
  }

  for (const el of all) {
    if (cutBy(el) <= CUT) continue
    const tr = el.closest('tr')
    if (tr && !isFolded(tr)) continue
    if ([...el.querySelectorAll('*')].some((inner) => cutBy(inner) > CUT)) continue
    const at = el.getBoundingClientRect()
    const row =
      tr ?? el.closest('li, header, [role="row"], [class*="-row"], [class*="-head"], [class*="-bar"]')
    if (!row || placedIn(el, row)) continue
    const peers = [...(row.parentElement?.children ?? [])].filter(
      (peer) => peer.className === row.className && visibleSet.has(peer),
    )
    const end = Math.min(
      ...peers.slice(0, 60).map((peer) => {
        const box = peer.getBoundingClientRect()
        const shift = box.top - row.getBoundingClientRect().top
        const right = inkOf(peer)
          .filter(
            (k) =>
              !el.contains(k.of) &&
              k.top < at.bottom + shift - 1 &&
              k.bottom > at.top + shift + 1 &&
              k.left >= at.right - 2,
          )
          .map((k) => k.left)
        return Math.min(...right, box.right - padOf(peer, 'paddingRight'))
      }),
    )
    if (end - at.right > ROOM)
      add(
        'cut-with-room',
        el,
        cutBy(el),
        `${Math.round(cutBy(el))}px of a text are cut off while its row keeps ${Math.round(end - at.right)}px empty beside it`,
      )
  }

  for (const el of document.querySelectorAll('[data-layout-ignore]'))
    if ((el.getAttribute('data-layout-ignore') ?? '').trim().length < 8)
      add(
        'ignore-without-reason',
        el,
        0,
        'data-layout-ignore must carry the reason, for example data-layout-ignore="the button of the job keeps this place free"',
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

  const pixels = (value: string): number => (value.endsWith('px') ? parseFloat(value) : NaN)
  const probe = document.createElement('div')
  probe.style.cssText =
    'position:absolute;visibility:hidden;pointer-events:none;block-size:var(--panel-max-l)'
  document.body.appendChild(probe)
  const largestBody = probe.getBoundingClientRect().height
  probe.remove()
  const stacked = 52 * parseFloat(getComputedStyle(document.documentElement).fontSize)
  for (const el of all) {
    if (!el.matches('.cell') || el.closest(IGNORE) || el.matches('[data-large]')) continue
    const body = [...el.children].find((c) => c.classList.contains('cell-body'))
    if (!body || (el.closest('.page')?.clientWidth ?? Infinity) < stacked) continue
    const rect = el.getBoundingClientRect()
    if (el.getAttribute('data-panel-size') === 'grow') continue
    if (el.getAttribute('data-panel-size') === 'flow') {
      if ((el.getAttribute('data-panel-reason') ?? '').trim().length < 8)
        add(
          'unbounded-panel',
          el,
          rect.height,
          'a flow panel must carry the reason it grows with its page, for example reason="the page is this one table"',
        )
      continue
    }
    const head = [...el.children].find((c) => c.classList.contains('cell-head'))
    const frame = getComputedStyle(el)
    const chrome =
      (head ? head.getBoundingClientRect().height : 0) +
      (parseFloat(frame.borderTopWidth) || 0) +
      (parseFloat(frame.borderBottomWidth) || 0)
    const caps = [
      pixels(getComputedStyle(el).maxBlockSize),
      pixels(getComputedStyle(body).maxBlockSize) + chrome,
    ]
    const declared = Math.min(...caps.filter((c) => Number.isFinite(c)))
    if (!Number.isFinite(declared)) {
      add(
        'unbounded-panel',
        el,
        rect.height,
        'neither the panel nor its body has a max-block-size: it can grow without limit',
      )
      continue
    }
    const fitsScreen = rect.height <= declared + TOL && rect.height <= window.innerHeight
    const limit = Math.max(window.innerHeight * 0.6, Math.min(declared, largestBody + chrome))
    if (!fitsScreen && rect.height > limit + TOL)
      add(
        'unbounded-panel',
        el,
        rect.height - limit,
        `the panel is ${Math.round(rect.height)}px tall, over max(60vh, its declared max) of ${Math.round(limit)}px`,
      )
  }

  const BAND = 48
  const HEIGHT_TOL = 8
  const panelOf = (el: Element): Element | null => {
    if (el.matches('.cell')) return el
    const kids = [...el.children].filter((c) => visibleSet.has(c))
    const only = kids.length === 1 ? kids[0] : undefined
    return only?.matches('.cell') ? only : null
  }
  for (const container of all) {
    const ccs = getComputedStyle(container)
    if (ccs.display === 'contents') continue
    const panels = [...container.children].filter((c) => {
      const position = getComputedStyle(c).position
      return visibleSet.has(c) && position !== 'fixed' && position !== 'absolute' && panelOf(c) !== null
    })
    if (panels.length < 2) continue
    const rect = container.getBoundingClientRect()
    const left = rect.left + container.clientLeft + (parseFloat(ccs.paddingLeft) || 0)
    const right =
      rect.left + container.clientLeft + container.clientWidth - (parseFloat(ccs.paddingRight) || 0)
    if (right - left < 200) continue
    const items = panels
      .map((el) => ({ el, r: el.getBoundingClientRect() }))
      .sort((a, b) => a.r.top - b.r.top || a.r.left - b.r.left)
    const rows: { top: number; items: typeof items }[] = []
    for (const it of items) {
      const row = rows.find((x) => Math.abs(x.top - it.r.top) < 6)
      if (row) row.items.push(it)
      else rows.push({ top: it.r.top, items: [it] })
    }
    const end = ({ top, items: own }: (typeof rows)[number]): number => {
      const bottom = Math.max(...own.map((i) => i.r.bottom))
      const beside = items.filter(({ r }) => r.top < top && r.bottom >= bottom - HEIGHT_TOL)
      return Math.max(...[...own, ...beside].map((i) => i.r.right))
    }
    const columnEnd = ({ r: first }: (typeof items)[number]): number =>
      items.reduce(
        (bottom, { r }) =>
          r.left < first.right && r.right > first.left && r.top >= bottom - TOL && r.top < bottom + BAND
            ? r.bottom
            : bottom,
        first.bottom,
      )
    const reaching = rows.filter((row) => end(row) >= right - 8)
    const packed = ccs.display === 'grid' || ccs.display === 'flex' || ccs.display === 'inline-flex'
    for (const row of rows) {
      const gap = right - end(row)
      const short =
        gap > BAND && (reaching.length > 0 ? !reaching.includes(row) : packed && row.items.length >= 2)
      if (short)
        add(
          'empty-band',
          container,
          gap,
          `a row of ${row.items.length} panel(s) ends ${Math.round(gap)}px before the content edge: the panels beside it should fill the row`,
        )
    }
    for (const row of rows) {
      if (row.items.length < 2 || row.items.some((i) => getComputedStyle(i.el).position === 'sticky'))
        continue
      const heights = row.items.map((i) => i.r.height)
      const diff = Math.max(...heights) - Math.min(...heights)
      const ends = row.items.map(columnEnd)
      if (diff > HEIGHT_TOL && Math.max(...ends) - Math.min(...ends) > HEIGHT_TOL)
        add(
          'row-height-mismatch',
          container,
          diff,
          `panels in one row differ in height by ${Math.round(diff)}px: a row shares one height, and a tall panel ends with the ones stacked beside it`,
        )
    }
  }

  const leafText = (el: Element): boolean =>
    el.matches(INTERACTIVE) ||
    [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? '').trim() !== '')
  /** True for a button that lies in the space a link of its row keeps free for it at its end. */
  const keepsRoomFor = (link: Element, button: Element): boolean => {
    if (link.parentElement !== button.parentElement || getComputedStyle(button).position !== 'absolute')
      return false
    const { left, right } = link.getBoundingClientRect()
    const over = button.getBoundingClientRect()
    return (
      over.left >= right - (parseFloat(getComputedStyle(link).paddingRight) || 0) - TOL ||
      over.right <= left + (parseFloat(getComputedStyle(link).paddingLeft) || 0) + TOL
    )
  }
  const layerIn = (row: Element, el: Element): Element | null => {
    for (let cur = el.parentElement; cur && cur !== row; cur = cur.parentElement)
      if (getComputedStyle(cur).position === 'fixed') return cur
    return null
  }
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
      const ra = lineBoxes(a)
      for (let j = i + 1; j < parts.length; j += 1) {
        const b = parts[j]
        if (!b || a.contains(b) || b.contains(a)) continue
        const o = overlapOf(ra, lineBoxes(b))
        if (o && layerIn(row, a) === layerIn(row, b) && !keepsRoomFor(a, b) && !keepsRoomFor(b, a))
          add(
            'row-overlap',
            a,
            Math.min(o.w, o.h),
            `overlaps ${path(b)} by ${Math.round(o.w)}x${Math.round(o.h)}px inside ${path(row)}`,
          )
      }
    }
  }

  const rowOf = (link: Element): Element | null => {
    for (let cur: Element | null = link; cur; cur = cur.parentElement)
      if (getComputedStyle(cur).position !== 'static') return cur
    return null
  }
  for (const readout of document.body.querySelectorAll('[data-tip], [title], [role="img"]')) {
    if (readout.closest('.row-link') || readout.querySelector('.row-link')) continue
    const box = visibleSet.has(readout) ? lineBoxes(readout)[0] : undefined
    if (!box) continue
    const hit = document.elementFromPoint((box.left + box.right) / 2, (box.top + box.bottom) / 2)
    const link = hit?.closest('.row-link')
    if (link && !readout.contains(hit) && rowOf(link)?.contains(readout))
      add(
        'covered-readout',
        readout,
        box.right - box.left,
        'lies under the link of its row, so nobody can read what it says under the pointer; give it the whole bind of Tooltip, or role="img"',
      )
  }

  for (const menu of document.querySelectorAll<HTMLElement>('.panel-menu')) {
    const title = menu.parentElement?.querySelector<HTMLElement>('.cell-title, .stat-title')
    if (!title || !visible(menu) || !visible(title)) continue
    const words = document.createRange()
    words.selectNodeContents(title)
    const line = words.getBoundingClientRect()
    const box = menu.getBoundingClientRect()
    const off = Math.abs((box.top + box.bottom) / 2 - (line.top + line.bottom) / 2)
    if (off > MENU_OFF)
      add('menu-off-title', menu, off, 'the menu of a panel does not stand on the line of its title')
  }

  const shownCells = (row: Element): Element[] =>
    [...row.children].filter((cell) => cell.getBoundingClientRect().width > 1)
  for (const table of document.querySelectorAll<HTMLElement>('.cell .dt:not(.is-stack)')) {
    const panel = table.closest('.cell')
    const row = [...table.querySelectorAll('tr')].find(
      (tr) => visibleSet.has(tr) && shownCells(tr).length > 1,
    )
    const cells = row ? shownCells(row) : []
    const first = cells[0]
    const last = cells.at(-1)
    if (!panel || !first || !last) continue
    const outer = panel.getBoundingClientRect()
    if (table.getBoundingClientRect().width > outer.width + TOL) continue
    const start =
      first.getBoundingClientRect().left + parseFloat(getComputedStyle(first).paddingInlineStart) - outer.left
    const end =
      outer.right - last.getBoundingClientRect().right + parseFloat(getComputedStyle(last).paddingInlineEnd)
    if (end < start - SIDES_OFF)
      add(
        'uneven-sides',
        table,
        start - end,
        `the first column keeps ${Math.round(start)}px to the edge of its panel, the last one that shows only ${Math.round(end)}px; a hidden last column takes the space with it`,
      )
  }

  const scrollerOf = (el: Element): HTMLElement | null => {
    for (let cur = el.parentElement; cur; cur = cur.parentElement)
      if (scrolls(getComputedStyle(cur).overflowY)) return cur
    return null
  }
  const isPinned = (el: Element | null, box: Element): boolean => {
    for (let cur = el; cur && cur !== box; cur = cur.parentElement)
      if (getComputedStyle(cur).position === 'sticky') return true
    return false
  }
  for (const head of all) {
    const cs = getComputedStyle(head)
    if (cs.position !== 'sticky' || cs.top === 'auto') continue
    if (head.previousElementSibling && head.matches('th, td')) continue
    const box = scrollerOf(head)
    const home = head.closest('table') ?? head.parentElement
    if (!box || !home || box.scrollHeight <= box.clientHeight + TOL) continue
    const was = box.scrollTop
    const goTo = (top: number): void => box.scrollTo({ top, behavior: 'instant' })
    goTo(0)
    const edge = box.getBoundingClientRect().top + box.clientTop
    const at = head.getBoundingClientRect()
    const rest = at.top - edge
    const room = home.getBoundingClientRect().bottom - at.bottom
    for (const part of [0.5, 1]) {
      const to = rest + Math.min(room, at.height * 3) * part
      if (to > box.scrollHeight - box.clientHeight || to < rest + at.height / 2) continue
      goTo(to)
      const gap = head.getBoundingClientRect().top - edge
      if (gap < -TOL) {
        add(
          'stuck-head',
          head,
          -gap,
          `a head that stays while its rows go by stands ${Math.round(-gap)}px over the edge of what scrolls, so it is cut`,
        )
        break
      }
      const middle = [0.1, 0.5, 0.9]
        .map((x) => document.elementFromPoint(at.left + at.width * x, edge + gap + at.height / 2))
        .find((el) => el && !el.contains(head) && !head.contains(el) && box.contains(el) && isPinned(el, box))
      if (middle) {
        add(
          'stuck-head',
          head,
          at.height,
          'a head that stays while its rows go by stands under another that stays',
        )
        break
      }
      if (gap <= TOL) continue
      const showing = [0.1, 0.3, 0.5, 0.7]
        .map((x) => document.elementFromPoint(at.left + at.width * x, edge + gap / 2))
        .find((el) => el && box.contains(el) && !el.contains(head) && !isPinned(el, box))
      if (showing) {
        add(
          'stuck-head',
          head,
          gap,
          `rows show in the ${Math.round(gap)}px over a head that stays while they go by`,
        )
        break
      }
    }
    goTo(was)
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
    const wide = 60 * parseFloat(getComputedStyle(document.documentElement).fontSize)
    const rail = document.querySelector('.page-rail')
    if (rail && !overflowing && getComputedStyle(rail).visibility !== 'hidden')
      add(
        'phantom-scrollbar',
        rail,
        rail.getBoundingClientRect().height,
        'the scrollbar of the page shows although the page has nothing to scroll',
      )
    if (overflowing) {
      const roomy = content.clientWidth >= wide
      const inner = all.filter(
        (el) =>
          (roomy ? el.closest('.cell') !== null : el.matches('.cell-body')) &&
          content.contains(el) &&
          el.clientHeight > 0 &&
          el.scrollHeight > el.clientHeight + TOL &&
          scrolls(getComputedStyle(el).overflowY),
      )
      for (const el of inner)
        add(
          'double-scroll',
          el,
          el.scrollHeight - el.clientHeight,
          `scrolls inside its panel while the page scrolls ${Math.round(content.scrollHeight - content.clientHeight)}px; share the screen in a .panel-frame, or show the whole list; under 52rem of page every panel shows all it has`,
        )
    }
    if (!overflowing) {
      const probe = document.createElement('div')
      probe.style.cssText = 'position:absolute;visibility:hidden;block-size:var(--space-6)'
      document.body.appendChild(probe)
      const allowed = probe.getBoundingClientRect().height
      probe.remove()
      let lowest = 0
      let lastPanel: Element | null = null
      for (const panel of content.querySelectorAll('.cell')) {
        if (panel.parentElement?.closest('.cell') || !visibleSet.has(panel)) continue
        const bottom = panel.getBoundingClientRect().bottom
        if (bottom > lowest) {
          lowest = bottom
          lastPanel = panel
        }
      }
      if (lastPanel && cr.bottom - lowest > allowed + TOL)
        add(
          'bottom-gap',
          lastPanel,
          cr.bottom - lowest,
          `the last panel stops ${Math.round(cr.bottom - lowest)}px above the bottom of the screen; the main panel fills the height that is left`,
        )
    }
  }

  for (const prose of document.querySelectorAll('.pr-md, .help-md')) {
    if (!visibleSet.has(prose)) continue
    for (const el of [prose, ...prose.querySelectorAll('*')]) {
      if (el.closest('pre')) continue
      const over = el.scrollWidth - el.clientWidth
      if (over > TOL && el.clientWidth > 0)
        add(
          'prose-hscroll',
          el,
          over,
          `rendered text scrolls ${Math.round(over)}px sideways; prose and its tables wrap to the width of the panel`,
        )
    }
  }

  return {
    url: location.href,
    viewport: { width: window.innerWidth, height: window.innerHeight },
    scanned: all.length,
    violations,
  }
}
