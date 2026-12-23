type Mark = { target: Pick<Element, 'toggleAttribute'>; isIntersecting: boolean }

let sight: IntersectionObserver | null = null

/** Notes on each mark whether it is out of sight. */
export const noteSight = (marks: readonly Mark[]): void => {
  for (const { target, isIntersecting } of marks) target.toggleAttribute('data-away', !isIntersecting)
}

const watched = (): IntersectionObserver | null => {
  if (typeof IntersectionObserver === 'undefined') return null
  sight ??= new IntersectionObserver(noteSight)
  return sight
}

/** The ref of a mark that turns: it rests out of sight. The browser hands only the marks near the window to the graphics card; for one that turns far from it the page itself works at every frame. */
export const turnsInSight = (mark: Element | null): (() => void) | undefined => {
  const marks = mark ? watched() : null
  if (!mark || !marks) return undefined
  marks.observe(mark)
  return () => marks.unobserve(mark)
}
