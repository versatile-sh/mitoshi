import { navPage } from './nav'
import { PAGE_KEYS } from './shortcuts'

/** What some keys do; without `join` one is pressed after the other. */
export type ShortcutRow = { keys: string[]; text: string; join?: '+' | 'or' }

export type ShortcutGroup = { title: string; rows: ShortcutRow[] }

const together = (keys: string[], text: string): ShortcutRow => ({ keys, text, join: '+' })
const either = (keys: string[], text: string): ShortcutRow => ({ keys, text, join: 'or' })
const one = (key: string, text: string): ShortcutRow => ({ keys: [key], text })

/** Every key the product listens to, by the place it works in, as the keyboard of the reader names them. */
export const shortcutGroups = (mac: boolean): ShortcutGroup[] => {
  const command = mac ? '⌘' : 'Ctrl'
  return [
    {
      title: 'Anywhere',
      rows: [
        together([command, 'K'], 'Search, or run an action'),
        one('/', 'Search'),
        ...(mac ? [] : [together(['Shift', 'F10'], 'Actions of the focused thing, like a right click')]),
        one('Shift', 'With a right click: the menu of the browser'),
        one('[', 'Fold or unfold the sidebar'),
        one('a', 'Ask Mitoshi, when the assistant is on'),
        one('?', 'Show this sheet'),
        one('Esc', 'Close a sheet or a menu'),
      ],
    },
    {
      title: 'In the search',
      rows: [
        either(['Up', 'Down'], 'Previous or next result'),
        either(['Home', 'End'], 'First or last result'),
        one('Enter', 'Open it, or do what it says'),
        together([command, 'Enter'], 'Open it in a new tab'),
        one('Tab', 'Its other actions'),
        together([mac ? 'Option' : 'Alt', 'S'], 'Make the repository a favourite'),
      ],
    },
    {
      title: 'Go to',
      rows: Object.entries(PAGE_KEYS).flatMap(([key, id]) => {
        const page = navPage(id)
        return page ? [{ keys: ['g', key], text: page.label }] : []
      }),
    },
    {
      title: 'Charts',
      rows: [
        either(['Left', 'Right'], 'Previous or next point'),
        either(['Home', 'End'], 'First or last point'),
      ],
    },
    {
      title: 'Timeline and canvas',
      rows: [either(['+', '-'], 'Zoom in or out'), one('0', 'Fit the whole run')],
    },
    {
      title: 'Test of a run',
      rows: [one('j', 'Next failure'), one('k', 'Previous failure')],
    },
    {
      title: 'Replay',
      rows: [
        either(['Left', 'Right'], 'Previous or next step'),
        either(['Home', 'End'], 'First or last step'),
        one('Space', 'Play or pause'),
        one('b', 'Page before or after the step'),
      ],
    },
    {
      title: 'Dashboard, while you edit it',
      rows: [together([command, 'Z'], 'Undo')],
    },
  ]
}
