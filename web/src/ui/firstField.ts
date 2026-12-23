const CONTROL = 'a[href], button:enabled, input:enabled, textarea:enabled, select:enabled'
const FIELD = 'input:not([type="checkbox"], [type="radio"]), textarea, select'

/** True where a field that takes the focus brings up a keyboard, which would cover what just opened. */
export const usesFinger = (): boolean => matchMedia('(pointer: coarse)').matches

/** The field a form or a dialog begins with, for the first focus; none with a finger. */
export const firstField = (root: HTMLElement | null): HTMLElement | null => {
  const first = usesFinger() ? null : root?.querySelector<HTMLElement>(CONTROL)
  return first?.matches(FIELD) ? first : null
}
