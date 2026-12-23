import type { Pane } from '../../lib/board'
import type { Kinds, Room } from '../../lib/boardLayout'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import { own } from '../../lib/own'
import type { TabItem } from '../../ui'
import type { ExtensionPanel } from '../extensions/types'
import { groups, panels, type GroupId, type PanelInfo, type Shape } from './catalog'

/** A panel with its id, as the gallery lists it. */
export type Listed = PanelInfo & { id: string }

const listed: readonly Listed[] = Object.entries(panels).map(([id, info]) => Object.assign({ id }, info))

const shapeOf = (chart: ExtensionPanel['chart']): Shape =>
  chart === 'table' ? 'list' : chart === 'stat' ? 'figure' : 'chart'

const addedBy = ({ id, title, extension, chart }: ExtensionPanel): Listed => ({
  id,
  title,
  asks: `Added by the extension ${extension}.`,
  shape: shapeOf(chart),
  group: 'extensions',
  from: 'extensions',
  draws: `x-${id.replace(':', '-')}`,
})

const added = createExternalStore<readonly Listed[]>([])

/** Makes the panels that extensions add to Home known beside those of Mitoshi. */
export const noteExtensions = (found: readonly ExtensionPanel[]): void => {
  const next = found.filter((p) => p.on.includes('home')).map(addedBy)
  if (JSON.stringify(next) !== JSON.stringify(added.get())) added.set(next)
}

/** The panel of an id, or undefined when neither this version of Mitoshi nor an extension in force has it. */
export const panelOf = (id: string): PanelInfo | undefined =>
  own(panels, id) ?? added.get().find((p) => p.id === id)

/** The panel of an id for a component, which hears of it when an extension comes or goes. */
export const usePanel = (id: string): PanelInfo | undefined => {
  useExternalStore(added)
  return panelOf(id)
}

/** The id the code of a panel draws it with, which a placeholder or an error in its place must have too. */
export const drawnAs = (id: string): string => panelOf(id)?.draws ?? id

/** The id of the one panel meant where the code of a page draws several together; a panel of Home without `draws` stands alone. */
export const onlyOf = (id: string): string | undefined => {
  const info = panelOf(id)
  return info?.draws ?? (info?.from === 'home' ? undefined : id)
}

export const isFigure = (p: Pane): boolean => panelOf(p.panel)?.shape === 'figure'

const least: Record<Shape, Room> = {
  figure: { w: 9, h: 6.25 },
  chart: { w: 16, h: 8 },
  list: { w: 15, h: 7 },
}

const leastOf = (p: Pane): Room => least[panelOf(p.panel)?.shape ?? 'list']

const TWO_LINES = 16

/** What the layout has to know of a pane, in rem: the words below a figure take one more line where it is narrow. */
export const kinds: Kinds = {
  narrowest: (p) => leastOf(p).w,
  lowest: (p, width) => leastOf(p).h + (isFigure(p) && width < TWO_LINES ? 1 : 0),
  isFigure,
}

const all = (): readonly Listed[] => (added.get().length > 0 ? [...listed, ...added.get()] : listed)

/** The panels of one group of the gallery. */
export const panelsOf = (group: GroupId): readonly Listed[] => all().filter((p) => p.group === group)

/** The groups that have a panel, for the tabs of the gallery. */
export const useGroups = (): TabItem<GroupId>[] =>
  useExternalStore(added).length > 0 ? groups : groups.filter((g) => g.value !== 'extensions')

const labelOf = (group: GroupId): string => groups.find((g) => g.value === group)?.label ?? ''

const holds = (text: string, words: readonly string[]): boolean => {
  const low = text.toLowerCase()
  return words.every((w) => low.includes(w))
}

/** The panels that have every word of the query in their name, their question or their group, the ones with it in the name first. */
export const matching = (query: string): readonly Listed[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  const named = all().filter((p) => holds(p.title, words))
  const about = all().filter(
    (p) => !named.includes(p) && holds(`${p.title} ${p.asks} ${labelOf(p.group)}`, words),
  )
  return [...named, ...about]
}
