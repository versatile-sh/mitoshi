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
] as const

export type Kind = (typeof kinds)[number]

/** One thing the search finds: its row, the texts it is found by, and how near it is to this person, which decides between two that fit equally well.
 * `behind` puts one of very many alike a step after what fits as well as it does. */
export type Entry = { item: PaletteItem; text: Prepared; near: number; behind: number }

/** What `near` counts for a favourite, and for what belongs to the repository on screen. */
export const FAVOURITE = 50
export const HERE = 25

type Described = Omit<PaletteItem, 'kind' | 'group'> & {
  kind: Kind
  names?: readonly string[] | undefined
  about?: string | undefined
  behind?: number | undefined
}

/** Short facts on one line, without the ones that are missing. */
export const line = (...facts: readonly (string | null | undefined)[]): string =>
  facts.filter(Boolean).join(' · ')

/** `names` are other names of the thing and `about` a text about it; both are searched and neither is shown. An action is found by what it does: the thing it is done to only counts as a text about it. */
export const entryOf = ({ names, about, behind = 0, ...item }: Described, near = 0): Entry => ({
  item,
  text: prepare(
    item.kind === 'Action'
      ? { label: item.label, kind: item.kind, names, about: line(item.detail, about) }
      : { ...item, names, about },
  ),
  near: near + kinds.length - kinds.indexOf(item.kind),
  behind,
})
