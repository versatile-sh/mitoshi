const FIRST = 32
const LETTERS = [
  26, 28, 45, 65, 57, 87, 74, 25, 32, 32, 55, 57, 28, 32, 28, 40, 57, 57, 57, 57, 57, 57, 57, 57, 57, 57, 28,
  28, 57, 57, 57, 46, 90, 67, 66, 64, 73, 56, 54, 73, 76, 37, 31, 65, 55, 93, 79, 79, 61, 79, 64, 55, 57, 75,
  63, 95, 64, 60, 58, 33, 40, 33, 57, 42, 33, 58, 63, 50, 63, 58, 37, 63, 64, 28, 28, 59, 28, 96, 64, 62, 63,
  63, 43, 49, 41, 64, 55, 83, 56, 55, 48, 39, 55, 39, 57,
]
const OTHER = 65
const WIDE = 100
const WIDE_FROM = 0x2000

const widthOf = (code: number): number => LETTERS[code - FIRST] ?? (code < WIDE_FROM ? OTHER : WIDE)

/** How many em every letter of the monospaced font takes. */
export const MONO_EM = 0.6

/** The width of a text in em, as the interface font draws it at weight 600; a lighter text takes a little less.
 * For rows that are laid out apart and so cannot take the width of the widest one from each other. */
export const emsOf = (text: string): number => {
  let sum = 0
  for (let i = 0; i < text.length; i++) sum += widthOf(text.charCodeAt(i))
  return sum / 100
}

/** The most rem that any of the items asks for, as a length in whole half rems. */
export const widestOf = <T>(items: readonly T[], remOf: (item: T) => number): string =>
  `${Math.ceil(2 * items.reduce((most, item) => Math.max(most, remOf(item)), 0)) / 2}rem`
