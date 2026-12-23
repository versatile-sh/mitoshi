/** The least height of the window, in rem, in which the panels of a fleet page keep their place and scroll inside; a page scrolls as a whole only under it. */
export const ROOM_ROWS = 34

/** A window too narrow for the filters and the actions of a page on one line: there the actions move into the menu of the first panel. */
export const NARROW_BAR = '(max-width: 30rem)'

/** A window with room for a list and, beside it, the thing that is open; a narrower one opens it in its row. */
export const BESIDE = '(min-width: 70rem)'
