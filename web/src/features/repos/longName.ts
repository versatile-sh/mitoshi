const WHOLE = 24
const TAIL = 14
const LEAST = 5
const HEAD = 11

/** The name of a repository in two pieces, cut before a word near its end; a short name is one piece.
 * Without room for both the end stays, because the names of a company that share their first words differ there. */
export const nameParts = (name: string): [start: string, end: string] => {
  if (name.length <= WHOLE) return [name, '']
  const word = name.slice(-TAIL, -LEAST).search(/[-_.]/)
  const at = name.length - TAIL + Math.max(0, word)
  return [name.slice(0, at), name.slice(at)]
}

/** A long name for a line of text, with its middle left out: "orders-api-…-number-104". */
export const shortName = (name: string): string => {
  const [start, end] = nameParts(name)
  return end ? `${start.slice(0, HEAD)}…${end}` : name
}
