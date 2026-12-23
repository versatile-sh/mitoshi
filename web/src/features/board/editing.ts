import { createExternalStore, useExternalStore } from '../../lib/externalStore'

const editing = createExternalStore(false)

/** Whether a board is being edited, for the page around it that has none of the code of a board. */
export const useIsEditing = (): boolean => useExternalStore(editing)

export const setEditing = editing.set
