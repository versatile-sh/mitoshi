import { createExternalStore } from '../lib/externalStore'

/** The point of a press of the right button or, with `touch`, of a finger, which hides more of the page. */
export type PressPoint = { x: number; y: number; touch: boolean }

/** Where the menu that a press is about to open hangs, in place of its own button. The menu that opens takes it. */
export const pressPoint = createExternalStore<PressPoint | null>(null)
