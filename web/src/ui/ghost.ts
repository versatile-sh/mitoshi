/** Past this many elements a copy costs more than the fade is worth, so the old content just goes. */
const MOST = 1500

const HEAVY = 'video, audio, iframe, canvas, object, embed'

type Scrolled = { at: number; top: number; left: number }

/** A still picture of an element as it was, made of its own markup: no ids, no names, no media, out of reach of the pointer, the keyboard and a screen reader. */
export type Ghost = { el: HTMLElement; scrolled: Scrolled[] }

const scrolledIn = (el: HTMLElement): Scrolled[] =>
  Array.from(el.querySelectorAll('*'), (n, at) => ({ at, top: n.scrollTop, left: n.scrollLeft })).filter(
    (s) => s.top !== 0 || s.left !== 0,
  )

/** Copies an element before it changes; null when it is too large to copy within a frame. */
export const ghostOf = (el: HTMLElement): Ghost | null => {
  if (el.getElementsByTagName('*').length > MOST) return null
  const copy = el.cloneNode(true)
  if (!(copy instanceof HTMLElement)) return null
  for (const n of [copy, ...copy.querySelectorAll('[id], [name]')]) {
    n.removeAttribute('id')
    n.removeAttribute('name')
  }
  for (const n of copy.querySelectorAll(HEAVY)) n.remove()
  copy.setAttribute('aria-hidden', 'true')
  copy.inert = true
  return { el: copy, scrolled: scrolledIn(el) }
}

/** Puts a ghost into `parent`, lets it leave with `frames` and removes it, also when the leave is cut short. */
export const leave = (
  ghost: Ghost,
  parent: HTMLElement,
  frames: Keyframe[],
  timing: KeyframeAnimationOptions,
): Animation => {
  parent.append(ghost.el)
  if (ghost.scrolled.length > 0) {
    const nodes = ghost.el.querySelectorAll('*')
    for (const s of ghost.scrolled) nodes[s.at]?.scrollTo({ top: s.top, left: s.left, behavior: 'instant' })
  }
  const gone = ghost.el.animate(frames, { fill: 'forwards', ...timing })
  const drop = (): void => ghost.el.remove()
  gone.addEventListener('finish', drop)
  gone.addEventListener('cancel', drop)
  return gone
}
