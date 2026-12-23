import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type HelpView = 'page' | 'glossary' | 'guide' | 'results'

export type HelpSide = 'start' | 'end'

/** Something Help can bring into sight: a part of the help of this page, a word of the glossary, or a guide and a place in it. */
export type HelpPlace = {
  view: Exclude<HelpView, 'results'>
  guide?: string | undefined
  anchor?: string | undefined
}

/** `find` is what is looked for, `before` the view that its results replaced, and `turn` counts what was asked for, so that the same place can be shown again. */
export type HelpState = {
  open: boolean
  view: HelpView
  guide: string | null
  anchor: string | null
  side: HelpSide
  find: string
  before: HelpView
  turn: number
}

const store = createExternalStore<HelpState>({
  open: false,
  view: 'page',
  guide: null,
  anchor: null,
  side: 'end',
  find: '',
  before: 'page',
  turn: 0,
})

export const useHelp = (): HelpState => useExternalStore(store)

/** The help state outside React, for event handlers and tests. */
export const readHelp = (): HelpState => store.get()

/** Opens the help drawer on the side of the control that asked for it, at a place or with the results for `find`. */
export const openHelp = (to: Partial<HelpPlace> & { side?: HelpSide; find?: string } = {}): void => {
  const { view = 'page', guide = null, anchor = null, side = 'end', find = '' } = to
  store.update(({ turn }) => ({
    open: true,
    view: find === '' ? view : 'results',
    guide,
    anchor,
    side,
    find,
    before: view,
    turn: turn + 1,
  }))
}

export const closeHelp = (): void => store.update((s) => (s.open ? { ...s, open: false } : s))

export const setHelpView = (view: HelpView): void => store.update((s) => ({ ...s, view }))

/** Brings a place into sight; what is looked for stays in its field. */
export const showInHelp = ({ view, guide, anchor }: HelpPlace): void =>
  store.update((s) => ({ ...s, view, guide: guide ?? s.guide, anchor: anchor ?? null, turn: s.turn + 1 }))

export const setHelpGuide = (guide: string, anchor: string | null = null): void =>
  showInHelp({ view: 'guide', guide, anchor: anchor ?? undefined })

/** Looks for a text: its results take the place of the view, which comes back when the field is empty. */
export const findHelp = (find: string): void =>
  store.update((s) => {
    const isAsked = find.trim() !== ''
    if (s.view === 'results') return { ...s, find, view: isAsked ? 'results' : s.before }
    return isAsked ? { ...s, find, view: 'results', before: s.view } : { ...s, find }
  })
