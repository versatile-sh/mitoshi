export type TextPart = { text: string; code: boolean }

/** A sentence cut at its backticks, so that a command or a name in it can be set as code. */
export const codeParts = (text: string): TextPart[] =>
  text
    .split('`')
    .map((part, i, all) => ({ text: part, code: i % 2 === 1 && i < all.length - 1 }))
    .filter((p) => p.text !== '')
