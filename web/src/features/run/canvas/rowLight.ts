/** The key of the row under a pointer, in the names or beside them; null outside the rows. */
export const rowUnder = (target: EventTarget | null): string | null =>
  target instanceof Element ? (target.closest<HTMLElement>('[data-row]')?.dataset.row ?? null) : null

/** Lights one row from end to end, wherever in it the pointer is, without drawing the rows again. */
export const lightRow = (stage: HTMLElement, key: string | null): void => {
  for (const lit of stage.querySelectorAll<HTMLElement>('[data-over]'))
    if (lit.dataset.row !== key) delete lit.dataset.over
  if (key === null) return
  const row = stage.querySelector<HTMLElement>(`[data-names] > [data-row="${CSS.escape(key)}"]`)
  if (row) row.dataset.over = ''
}
