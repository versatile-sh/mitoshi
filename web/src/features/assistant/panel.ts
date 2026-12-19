import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type AssistantPanel = { open: boolean; view: 'chat' | 'history' }

const store = createExternalStore<AssistantPanel>({ open: false, view: 'chat' })

export const useAssistantPanel = (): AssistantPanel => useExternalStore(store)

export const openAssistant = (): void => store.set({ open: true, view: 'chat' })

export const closeAssistant = (): void => store.update((s) => (s.open ? { ...s, open: false } : s))

export const toggleAssistant = (): void => store.update((s) => ({ open: !s.open, view: 'chat' }))

export const showAssistantView = (view: AssistantPanel['view']): void => store.update((s) => ({ ...s, view }))
