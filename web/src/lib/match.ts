/** A piece of a text that a search found: from `start` up to `end`, which is the first letter after it. */
export type Range = readonly [start: number, end: number]

/** A typed text ready to be looked for: the whole of it, and its words, each of which must be found. */
export type Query = { whole: string; words: readonly string[] }

/** The texts a result shows: its name, the words beside it, of which the first `own` letters name it as well, and what kind of thing it is. */
export type Shown = {
  label: string
  detail?: string | undefined
  own?: number | undefined
  kind?: string | undefined
}

/** What a result is found by: the texts it shows, other names it has, a fact of it such as who started a run, and words about it. The last three are not shown. */
export type Findable = Shown & {
  names?: readonly string[] | undefined
  fact?: string | undefined
  about?: string | undefined
}

/** A `Findable` with its texts ready to be compared, made once for as many searches as follow. */
export type Prepared = {
  label: string
  detail: string
  own: number
  kind: string
  names: readonly string[]
  fact: string
  about: string
}

/** What a word costs that a result only spells: its letters are there, the word is not. */
export const LETTERS = 10

type Hit = { at: number; cost: number }

const STARTS = 1
const STARTS_A_WORD = 2
const INSIDE = 3
const WHOLE_NUMBER = 0.5
const BESIDE = 3
const FACT = 4
const KIND = 5
const ABOUT = 11
const SHORT_LABEL = 80
const SCATTERED_WORD = 3

const NOT_ASCII = /[\u0080-\uffff]/g
const NUMBER = /^#?\d+$/
const A_LONG_WORD = /[^a-z0-9\u0080-\uffff][a-z0-9\u0080-\uffff]{4}/

/** Small letters without accents, one for each letter of the text, so that a place in it is a place in the text. */
export const fold = (text: string): string =>
  text.replace(NOT_ASCII, (letter) => letter.normalize('NFD').charAt(0)).toLowerCase()

/** Reads what a person typed. A slash and a number sign part two words, so that `owner/name#12` finds both. */
export const readQuery = (text: string): Query => {
  const whole = fold(text).trim().replace(/\s+/g, ' ')
  return { whole, words: whole.split(/[\s/]+|(?=#)/).filter(Boolean) }
}

export const prepare = (found: Findable): Prepared => ({
  label: fold(found.label),
  detail: fold(found.detail ?? ''),
  own: found.own ?? 0,
  kind: fold(found.kind ?? ''),
  names: (found.names ?? []).map(fold),
  fact: fold(found.fact ?? ''),
  about: fold(found.about ?? ''),
})

const isDigit = (code: number): boolean => code >= 48 && code <= 57

const isLetter = (code: number): boolean => isDigit(code) || (code >= 97 && code <= 122) || code > 127

const startsWord = (text: string, at: number): boolean => at === 0 || !isLetter(text.charCodeAt(at - 1))

/** The start of the text, or of one of its facts that a middle dot parts. */
const startsFact = (text: string, at: number): boolean => at === 0 || text.startsWith(' · ', at - 3)

const placeAt = (text: string, at: number): number =>
  startsFact(text, at) ? STARTS : startsWord(text, at) ? STARTS_A_WORD : INSIDE

const hitIn = (text: string, word: string): Hit | null => {
  let at = text.indexOf(word)
  if (at === -1) return null
  const isNumber = NUMBER.test(word)
  let best: Hit | null = null
  for (; at !== -1; at = text.indexOf(word, at + 1)) {
    const place = placeAt(text, at)
    const whole = isNumber && place < INSIDE && !isDigit(text.charCodeAt(at + word.length))
    const cost = whole ? place - WHOLE_NUMBER : place
    if (best === null || cost < best.cost) best = { at, cost }
    if (whole || (!isNumber && place < INSIDE)) break
  }
  return best
}

const farther = (hit: Hit | null, by: number): Hit | null => hit && { at: hit.at, cost: hit.cost + by }

const hitBeside = ({ detail, own }: Prepared, word: string): Hit | null =>
  (own > 0 ? hitIn(detail.slice(0, own), word) : null) ?? farther(hitIn(detail, word), BESIDE)

const costIn = (word: string, s: Prepared): number => {
  const named = hitIn(s.label, word)?.cost ?? Infinity
  if (named <= STARTS) return named
  const others = s.names.map((name) => hitIn(name, word)?.cost ?? Infinity)
  const near = Math.min(named, hitBeside(s, word)?.cost ?? Infinity, ...others)
  if (near <= FACT) return near
  const fact = farther(hitIn(s.fact, word), FACT)?.cost ?? Infinity
  const kind = farther(hitIn(s.kind, word), KIND)?.cost ?? Infinity
  const about = farther(hitIn(s.about, word), ABOUT)?.cost ?? Infinity
  return Math.min(near, fact, kind, about)
}

/** The pieces that spell a word in a short text, each at the start of the next word, such as `gaw` in "GitHub App and webhook"; null when there are none.
 * Only a word of three letters or less is left out, or any sentence would spell anything. */
const initials = (text: string, word: string): Range[] | null => {
  const failed = new Set<number>()
  const from = (start: number, done: number): Range[] | null => {
    if (done === word.length) return []
    const state = start * word.length + done
    if (failed.has(state)) return null
    const letter = word.charAt(done)
    for (let at = text.indexOf(letter, start); at !== -1; at = text.indexOf(letter, at + 1)) {
      if (!startsWord(text, at)) continue
      if (done > 0 && A_LONG_WORD.test(text.slice(start, at))) break
      let size = 1
      while (done + size < word.length && text.charAt(at + size) === word.charAt(done + size)) size += 1
      for (; size > 0; size -= 1) {
        const rest = from(at + size, done + size)
        if (rest) return [[at, at + size], ...rest]
      }
    }
    failed.add(state)
    return null
  }
  return word.length > 1 && text.length <= SHORT_LABEL ? from(0, 0) : null
}

/** The letters of a word in their order, wherever they are, the first one at the start of a word of a short text. */
const scattered = (text: string, word: string): Range[] | null => {
  if (word.length < SCATTERED_WORD || text.length > SHORT_LABEL) return null
  for (
    let first = text.indexOf(word.charAt(0));
    first !== -1;
    first = text.indexOf(word.charAt(0), first + 1)
  ) {
    if (!startsWord(text, first)) continue
    const found: Range[] = []
    let at = first
    for (const letter of word) {
      at = text.indexOf(letter, at)
      if (at === -1) return null
      found.push([at, at + 1])
      at += 1
    }
    return found
  }
  return null
}

const lettersIn = (text: string, word: string, loose: boolean): Range[] | null =>
  initials(text, word) ?? (loose ? scattered(text, word) : null)

const isName = (whole: string, { label, names, own, detail }: Prepared): boolean =>
  label === whole || names.includes(whole) || (own > 0 && detail.slice(0, own) === whole)

/** How far a result is from what was typed: 0 for its very name, then the start of the name, the start of a word, the inside of one, the words beside it, and letters in their order.
 * Null when a word is not there. With `loose` the letters may be anywhere. */
export const scoreOf = ({ whole, words }: Query, s: Prepared, loose = false): number | null => {
  if (words.length === 0 || isName(whole, s)) return 0
  let sum = 0
  for (const word of words) {
    const plain = costIn(word, s)
    if (plain !== Infinity) sum += plain
    else if (lettersIn(s.label, word, loose)) sum += LETTERS
    else return null
  }
  return words.length > 1 ? Math.min(sum, costIn(whole, s)) : sum
}

/** Whether a result with this score has at least one of the words itself, and not only in the words about it. */
export const isNamed = ({ words }: Query, score: number): boolean => score <= ABOUT * words.length

/** The ranges in the order of the text, those that touch or overlap as one. */
const joined = (ranges: readonly Range[]): Range[] =>
  ranges
    .toSorted((a, b) => a[0] - b[0] || b[1] - a[1])
    .reduce<Range[]>((all, [start, end]) => {
      const last = all.at(-1)
      if (last && start <= last[1]) all[all.length - 1] = [last[0], Math.max(last[1], end)]
      else all.push([start, end])
      return all
    }, [])

export type Marks = { label: Range[]; detail: Range[]; kind: Range[] }

/** Where the shown texts of a result have what was typed: each word once, in the text where it fits best. */
export const marksOf = ({ words }: Query, shown: Shown): Marks => {
  const s = prepare(shown)
  const marks: Marks = { label: [], detail: [], kind: [] }
  for (const word of words) {
    const hits = [
      { on: marks.label, hit: hitIn(s.label, word) },
      { on: marks.detail, hit: hitBeside(s, word) },
      { on: marks.kind, hit: farther(hitIn(s.kind, word), KIND) },
    ]
    const best = hits
      .flatMap(({ on, hit }) => (hit ? [{ on, hit }] : []))
      .toSorted((a, b) => a.hit.cost - b.hit.cost)[0]
    if (best) best.on.push([best.hit.at, best.hit.at + word.length])
    else marks.label.push(...(lettersIn(s.label, word, true) ?? []))
  }
  return { label: joined(marks.label), detail: joined(marks.detail), kind: joined(marks.kind) }
}
