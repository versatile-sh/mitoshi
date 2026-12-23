const MARK = 'data-holds-large'

/** Marks every box around a panel, so that a style can tell what leads to it without looking through the page on each change; the answer takes the marks away. */
export const markWayTo = (panel: Element): (() => void) => {
  const around: Element[] = []
  for (let at = panel.parentElement; at; at = at.parentElement) around.push(at)
  for (const box of around) box.setAttribute(MARK, '')
  return () => {
    for (const box of around) box.removeAttribute(MARK)
  }
}
