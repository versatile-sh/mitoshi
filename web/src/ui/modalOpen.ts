const MODAL = 'dialog[open], [data-slot="dialog-content"], [data-slot="drawer-content"]'

/** True while a dialog, palette or drawer is on screen, whichever engine draws it. */
export const isModalOpen = (): boolean => document.querySelector(MODAL) !== null
