const WORTH_IT = 0.8
const LARGE = '[data-large], [data-whole]'
const FIXED = '.board [inert], [data-column]'

/** Whether a panel of a page would gain from having all of it. */
export const canGrow = (panel: HTMLElement | null): boolean => {
  const room = panel?.closest('.page')?.parentElement
  if (!panel || !room || !panel.classList.contains('cell')) return false
  const { width, height } = panel.getBoundingClientRect()
  return width > 0 && width * height < room.clientWidth * room.clientHeight * WORTH_IT
}

export type SizedPanel = { id: string; title: string; large: boolean }

const titleOf = ({ id }: HTMLElement): string => document.getElementById(`${id}-title`)?.textContent ?? ''

const isLarge = (panel: HTMLElement): boolean => panel.closest(LARGE) !== null

/** The panels on screen that can have the whole page, or the one that has it. A panel of a board that is edited, or that is one column, keeps to its place. */
export const sizedPanels = (): SizedPanel[] => {
  const all = [...document.querySelectorAll<HTMLElement>('.page section.cell[id]')].filter(
    (panel) => panel.closest(FIXED) === null && titleOf(panel) !== '',
  )
  const large = all.filter(isLarge)
  return (large.length > 0 ? large : all.filter(canGrow)).map((panel) => ({
    id: panel.id,
    title: titleOf(panel),
    large: isLarge(panel),
  }))
}
