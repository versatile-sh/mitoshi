export const KEYBOARD_FOCUS = 'data-keyboard-focus'

/** Whether the keyboard brought the focus to `el`: only then may a ring, a tooltip or a reading open by itself. */
export const focusedByKeyboard = (el: Element): boolean => el.hasAttribute(KEYBOARD_FOCUS)
