import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type HelpView = 'page' | 'glossary' | 'guide'

export type HelpState = { open: boolean; view: HelpView; guide: string | null; anchor: string | null }

const store = createExternalStore<HelpState>({ open: false, view: 'page', guide: null, anchor: null })

export const useHelp = (): HelpState => useExternalStore(store)

export const openHelp = (to: { view?: HelpView; guide?: string; anchor?: string } = {}): void =>
  store.set({ open: true, view: to.view ?? 'page', guide: to.guide ?? null, anchor: to.anchor ?? null })

export const closeHelp = (): void => store.update((s) => (s.open ? { ...s, open: false } : s))

export const setHelpView = (view: HelpView): void => store.update((s) => ({ ...s, view }))

export const setHelpGuide = (guide: string, anchor: string | null = null): void =>
  store.update((s) => ({ ...s, view: 'guide', guide, anchor }))
