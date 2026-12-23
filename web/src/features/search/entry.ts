import { prepare, type Prepared } from '../../lib/match'
import type { PaletteItem } from '../../ui'

/** What a result can be, in the order in which two that fit equally well follow each other. */
export const kinds = [
  'Page',
  'Repository',
  'Action',
  'Tab',
  'Workflow',
  'Pull request',
  'Run',
  'Setting',
  'Job',
  'Changed file',
] as const

export type Kind = (typeof kinds)[number]

/** One thing the search finds: its row, the texts it is found by, those of them that the row does not show, and how near it is to this person, which decides between two that fit equally well.
 * `behind` puts one of very many alike a step after what fits as well as it does. */
export type Entry = {
  item: PaletteItem
  text: Prepared
  unseen: { names: readonly string[]; texts: readonly string[] }
  near: number
  behind: number
}

/** What `near` counts for a favourite, and for what belongs to the repository on screen. */
export const FAVOURITE = 50
export const HERE = 25

type Described = Omit<PaletteItem, 'kind' | 'group'> & {
  kind: Kind
  names?: readonly string[] | undefined
  fact?: string | undefined
  about?: string | undefined
  behind?: number | undefined
}

/** Short facts on one line, without the ones that are missing. */
export const line = (...facts: readonly (string | null | undefined)[]): string =>
  facts.filter(Boolean).join(' · ')

/** `names` are other names of the thing, `fact` is something true of it and `about` are words about it; the row shows none of them unless it was found by it. An action is found by what it does: the thing it is done to only counts as words about it. */
export const entryOf = (
  { names = [], fact = '', about = '', behind = 0, ...item }: Described,
  near = 0,
): Entry => ({
  item,
  text: prepare(
    item.kind === 'Action'
      ? { label: item.label, kind: item.kind, names, about: line(item.detail, about) }
      : { ...item, names, fact, about },
  ),
  unseen: { names, texts: [fact, about] },
  near: near + kinds.length - kinds.indexOf(item.kind),
  behind,
})

/** An entry for a list of one kind of thing: its row does not name the kind, and nothing is found by it. */
export const ofOneKind = (entry: Entry): Entry => ({
  ...entry,
  item: { ...entry.item, kind: undefined },
  text: { ...entry.text, kind: '' },
})
