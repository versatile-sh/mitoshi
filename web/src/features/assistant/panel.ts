import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type AssistantPanel = { open: boolean; view: 'chat' | 'history' }

const store = createExternalStore<AssistantPanel>({ open: false, view: 'chat' })

export const useAssistantPanel = (): AssistantPanel => useExternalStore(store)

/** Whether the panel was asked for, also while its code is still on the way. */
export const assistantIsOpen = (): boolean => store.get().open

export const openAssistant = (): void => store.set({ open: true, view: 'chat' })

export const closeAssistant = (): void => store.update((s) => (s.open ? { ...s, open: false } : s))

export const showAssistantView = (view: AssistantPanel['view']): void => store.update((s) => ({ ...s, view }))
