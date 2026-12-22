import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'

const PARTS = /\d[\d.,]*|[^\d]+/g

const isDigit = (c: string | undefined): c is string => c !== undefined && c >= '0' && c <= '9'

/** The figure a text says, for telling whether a change goes up or down: `1h 02m` is more than `58m 10s`. */
export const weigh = (text: string): number => {
  const parts = text.match(PARTS) ?? []
  const units: Record<string, number> = { d: 86_400, h: 3600, m: 60, s: 1 }
  let sum = 0
  parts.forEach((p, i) => {
    if (!isDigit(p[0])) return
    const unit = parts[i + 1]?.trim()[0] ?? ''
    sum += Number(p.replaceAll(',', '')) * (units[unit] ?? 1)
  })
  return sum
}

/** For every character of `next` the one it takes the place of, matched from the right inside each number; null where nothing rolls. */
export const rolls = (before: string, next: string): (string | null)[] => {
  const was = before.match(PARTS) ?? []
  const now = next.match(PARTS) ?? []
  const shift = was.length - now.length
  return now.flatMap((part, i) => {
    const old = was[i + shift] ?? ''
    return Array.from(part, (c, j) => {
      if (!isDigit(c)) return null
      const o = old[old.length - part.length + j]
      if (o === c) return null
      return isDigit(o) ? o : ' '
    })
  })
}

/** Whether a change is worth rolling: a digit moves, and most of the ones that do take the place of another, so the figure never thins out to its units. */
export const canRoll = (plan: readonly (string | null)[]): boolean => {
  const moving = plan.filter((p) => p !== null)
  return moving.length > 0 && moving.filter((p) => p === ' ').length * 2 <= moving.length
}

type Column = { cell: HTMLElement; now: HTMLElement; was: HTMLElement }

const column = (c: string, old: string): Column => {
  const cell = document.createElement('span')
  const now = document.createElement('span')
  const was = document.createElement('span')
  cell.className = 'roll'
  now.textContent = c
  was.textContent = old
  was.className = 'roll-was'
  cell.append(now, was)
  return { cell, now, was }
}

const wrap = (copy: HTMLElement, plan: (string | null)[]): Column[] => {
  const texts = document.createTreeWalker(copy, NodeFilter.SHOW_TEXT)
  const nodes: Text[] = []
  while (texts.nextNode()) if (texts.currentNode instanceof Text) nodes.push(texts.currentNode)
  const made: Column[] = []
  let at = 0
  for (const node of nodes) {
    const pieces = Array.from(node.data, (c) => {
      const old = plan[at] ?? null
      at += 1
      if (old === null) return document.createTextNode(c)
      const one = column(c, old)
      made.push(one)
      return one.cell
    })
    node.replaceWith(...pieces)
  }
  return made
}

const running = new WeakMap<HTMLElement, () => void>()

/** Rolls the digits of a figure that changed from their old value, up for more and down for less; a first value and one of another shape just stand there.
 * A copy laid over the figure does the moving, so the text itself is right, selectable and readable from the first frame. */
export const roll = (figure: HTMLElement, before: string): void => {
  running.get(figure)?.()
  const next = figure.textContent
  const host = figure.parentElement
  if (!host || before === next || prefersReducedMotion() || typeof figure.animate !== 'function') return
  const plan = rolls(before, next)
  if (!canRoll(plan)) return
  const copy = figure.cloneNode(true)
  if (!(copy instanceof HTMLElement)) return
  const columns = wrap(copy, plan)
  copy.setAttribute('aria-hidden', 'true')
  copy.classList.add('roll-copy')
  copy.style.insetBlockStart = `${figure.offsetTop}px`
  copy.style.insetInlineStart = `${figure.offsetLeft}px`
  figure.after(copy)
  const timing = { duration: MOTION.morph, easing: EASE.settle }
  const way = weigh(next) >= weigh(before) ? 100 : -100
  const hide = figure.animate([{ opacity: 0 }, { opacity: 0 }], timing)
  const moves = columns.flatMap(({ now, was }) => [
    now.animate(
      [
        { transform: `translateY(${way}%)`, opacity: 0 },
        { transform: 'none', opacity: 1 },
      ],
      timing,
    ),
    was.animate(
      [
        { transform: 'none', opacity: 1 },
        { transform: `translateY(${-way}%)`, opacity: 0 },
      ],
      {
        ...timing,
        fill: 'forwards',
      },
    ),
  ])
  const stop = (): void => {
    running.delete(figure)
    copy.remove()
    hide.cancel()
    for (const m of moves) m.cancel()
  }
  running.set(figure, stop)
  hide.addEventListener('finish', stop)
}
