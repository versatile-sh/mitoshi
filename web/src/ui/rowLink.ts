import { addressOf } from '../app/address'

/** What only reads something out under the pointer; `parts.css` lifts it above the link that covers its row. */
export const READOUTS = ['[data-tip]', '[title]', "[role='img']"] as const

const READOUT = READOUTS.join(', ')
const ROW = 'tr, li, article, .stat'
const ACTS = "a, button, input, label, select, summary, textarea, [role='button']"

const rowLinkOf = (at: Element): HTMLElement | null => {
  const readout = at.closest(READOUT)
  if (!readout || at.closest(ACTS)) return null
  for (let row = readout.closest(ROW); row; row = row.parentElement?.closest(ROW) ?? null)
    for (const link of row.querySelectorAll<HTMLElement>('.row-link'))
      if (link.closest(ROW) === row) return link
  return null
}

type Press = Pick<MouseEvent, 'button' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'defaultPrevented' | 'target'>

const isPlain = (e: Press): boolean => e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey

const addressIn = (link: HTMLAnchorElement): string =>
  link.matches('.route-link') ? addressOf(link.href) : link.href

const followRow = (e: Press): void => {
  if (e.defaultPrevented || e.button > 1 || !(e.target instanceof Element)) return
  const link = rowLinkOf(e.target)
  if (!link || getSelection()?.isCollapsed === false) return
  if (isPlain(e) || !(link instanceof HTMLAnchorElement)) link.click()
  else window.open(addressIn(link), '_blank', 'noopener')
}

/** Takes a click on a readout where a click beside it goes: to the link of its row, or to the nearest row around it that has one. Returns how to stop. */
export const followRows = (): (() => void) => {
  document.addEventListener('click', followRow)
  document.addEventListener('auxclick', followRow)
  return () => {
    document.removeEventListener('click', followRow)
    document.removeEventListener('auxclick', followRow)
  }
}
