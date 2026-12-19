import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type HelpView = 'page' | 'glossary' | 'guide'

export type HelpSide = 'start' | 'end'

export type HelpState = { open: boolean; view: HelpView; guide: string | null; anchor: string | null; side: HelpSide }

const store = createExternalStore<HelpState>({ open: false, view: 'page', guide: null, anchor: null, side: 'end' })

export const useHelp = (): HelpState => useExternalStore(store)

/** The help state outside React, for event handlers and tests. */
export const readHelp = (): HelpState => store.get()

/** Opens the help drawer on the side of the control that asked for it. */
export const openHelp = (to: { view?: HelpView; guide?: string; anchor?: string; side?: HelpSide } = {}): void =>
  store.set({
    open: true,
    view: to.view ?? 'page',
    guide: to.guide ?? null,
    anchor: to.anchor ?? null,
    side: to.side ?? 'end',
  })

export const closeHelp = (): void => store.update((s) => (s.open ? { ...s, open: false } : s))

export const setHelpView = (view: HelpView): void => store.update((s) => ({ ...s, view }))

export const setHelpGuide = (guide: string, anchor: string | null = null): void =>
  store.update((s) => ({ ...s, view: 'guide', guide, anchor }))
