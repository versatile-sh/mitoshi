import {
  fold,
  LETTERS,
  marksOf,
  prepare,
  readQuery,
  scoreOf,
  type Marks,
  type Prepared,
  type Query,
  type Range,
} from '../../lib/match'
import type { Term } from './glossary'
import type { GuideEntry } from './guides'
import type { HelpPlace } from './helpStore'
import { linesOf, slugify, textOf, type Block } from './markdown'
import type { PageHelp } from './pageHelp'

/** One place that the search of Help finds: its name, where it stands, what is written there, what is `around` it and what opens it.
 * `near` parts two that fit equally well, and `behind` puts a row of a table after a chapter, and a sentence after a name. */
export type HelpEntry = {
  id: string
  label: string
  where: string
  text: string
  to: HelpPlace
  named: Prepared
  said: string
  around: string
  near: number
  behind: number
}

type Written = Omit<HelpEntry, 'named' | 'said' | 'around' | 'behind'> & {
  names?: readonly string[]
  around?: string
  behind?: number
}

const HERE = 3
const WORDS = 2
const GUIDE = 1
const FOR_PROGRAMS = 0

const A_ROW = 1.5
const A_LONG_NAME = 3
const WORDS_OF_A_NAME = 6

const forPrograms: ReadonlySet<string> = new Set([
  '11-api',
  '15-agents',
  '16-releases',
  '17-agent-task-guides',
])

/** Whether a row is called by a whole sentence, such as the text of an error. */
const isSentence = (name: string): boolean => name.split(' ').length > WORDS_OF_A_NAME

const entryOf = ({ names = [], around = '', behind = 0, ...entry }: Written): HelpEntry => ({
  ...entry,
  behind: behind + (isSentence(entry.label) ? A_LONG_NAME : 0),
  named: prepare({ label: entry.label, names }),
  said: fold(entry.text),
  around: fold(around),
})

/** The id in the document of a part of the help of a page, or of a word of the glossary. */
export const helpId = (name: string): string => `help-${slugify(name)}`

/** The help of a page as a list of its parts, the page itself first. */
export const partsOfPage = ({ title, summary, panels, reading }: PageHelp): PageHelp['panels'] => [
  { name: title, text: summary },
  ...panels,
  ...(reading === undefined ? [] : [{ name: 'How to read it', text: reading }]),
]

/** What the search finds in the help of the page on screen. */
export const pageEntries = (help: PageHelp): HelpEntry[] =>
  partsOfPage(help).map(({ name, text }) =>
    entryOf({
      id: `page:${name}`,
      label: name,
      where: 'This page',
      text,
      to: { view: 'page', anchor: helpId(name) },
      near: HERE,
    }),
  )

/** What it finds in the glossary: each word, also by its other name. */
export const wordEntries = (terms: readonly Term[]): HelpEntry[] =>
  terms.map(({ term, also, meaning }) =>
    entryOf({
      id: `word:${term}`,
      label: term,
      where: 'Glossary',
      text: also === undefined ? meaning : `Also called ${also}. ${meaning}`,
      to: { view: 'glossary', anchor: helpId(term) },
      names: also === undefined ? [] : also.split(/ or | and |, /),
      near: WORDS,
    }),
  )

type Part = {
  label: string
  at: string | null
  around: string
  behind: number
  said: string[]
  code: string[]
  rows: string[]
}

const partOf = (label: string, at: string | null, around = '', said: string[] = [], behind = 0): Part => ({
  label,
  at,
  around,
  behind,
  said,
  code: [],
  rows: [],
})

const textOfPart = ({ said, code, rows }: Part): string => {
  const own = [...said, ...code]
  return (own.length > 0 ? own.join(' ') : rows.join(', ')).replace(/\s+/g, ' ').trim()
}

/** What it finds in a guide: the guide itself with its first words, each chapter with its text, and each row of a table. */
export const guideEntries = (
  { slug, title }: Pick<GuideEntry, 'slug' | 'title'>,
  blocks: readonly Block[],
): HelpEntry[] => {
  let open = partOf(title, null)
  const parts = [open]
  for (const block of blocks) {
    if (block.t === 'heading') {
      if (block.level === 1) continue
      open = partOf(textOf(block.c), block.id, title)
      parts.push(open)
    } else if (block.t === 'table') {
      const around = open.at === null ? title : `${title} · ${open.label}`
      block.rows.forEach(([name = [], ...cells], i) => {
        const label = textOf(name)
        if (label === '') return
        open.rows.push(label)
        parts.push(partOf(label, block.ids[i] ?? null, around, [cells.map(textOf).join(' · ')], A_ROW))
      })
    } else (block.t === 'code' ? open.code : open.said).push(...linesOf(block).map(textOf))
  }
  return parts.map((part) =>
    entryOf({
      id: `${slug}#${part.at ?? ''}`,
      label: part.label,
      where: part.at === null ? 'Guide' : title,
      text: textOfPart(part),
      to: { view: 'guide', guide: slug, anchor: part.at ?? undefined },
      around: part.around,
      near: forPrograms.has(slug) ? FOR_PROGRAMS : GUIDE,
      behind: part.behind,
    }),
  )
}

const small: ReadonlySet<string> = new Set(
  'a an and any are as at be by can did do does for from has have how i if in is it its me my not of on or our should so that the their them there this to was we what when where which who why will with you your'.split(
    ' ',
  ),
)

const stemOf = (word: string): string => {
  if (word.length < 4) return word
  if (/(?:sh|ch|ss|x)es$/.test(word)) return word.slice(0, -2)
  return word.replace(word.length > 5 ? /(?:ies|y|(?<!s)s)$/ : /(?<!s)s$/, '')
}

/** Reads a question as the words it is about: "how do I connect repositories?" asks for `connect` and `repositor`, which "repository" begins with as well. */
export const readQuestion = (text: string): Query => {
  const { words } = readQuery(text.replace(/[?!,;:"“”()]/g, ' '))
  const about = words.filter((word) => !small.has(word))
  const stems = (about.length > 0 ? about : words).map(stemOf)
  return { whole: stems.join(' '), words: stems }
}

const LETTER = /[a-z0-9\u0080-\uffff]/

/** Where the next word of a text begins with `word`, or -1. */
const placeIn = (text: string, word: string, from = 0): number => {
  let at = text.indexOf(word, from)
  while (at > 0 && LETTER.test(text.charAt(at - 1))) at = text.indexOf(word, at + 1)
  return at
}

const ENDS_SOON = /^[a-z0-9\u0080-\uffff]{0,3}(?![a-z0-9\u0080-\uffff])/

/** How many words of a text begin with `word`, and whether one of them is the word itself in any of its forms: "added" is "add", "address" is not. */
const wordsIn = (text: string, word: string): { times: number; isThere: boolean } => {
  let times = 0
  let isThere = false
  for (let at = placeIn(text, word); at !== -1; at = placeIn(text, word, at + word.length)) {
    times += 1
    isThere ||= ENDS_SOON.test(text.slice(at + word.length, at + word.length + 4))
  }
  return { times, isThere }
}

const AROUND = 4
const IN_THE_TEXT = 12
const ANOTHER_WORD = 6

/** What a word costs in a place, and whether the place has it itself and not only the chapter or the guide it stands in. */
type Hit = { cost: number; times: number; own: boolean }

const hitOf = ({ named, said, around }: HelpEntry, word: string, loose: boolean): Hit | null => {
  const { times, isThere } = wordsIn(said, word)
  const byName = scoreOf({ whole: word, words: [word] }, named, loose)
  if (byName !== null && (loose || byName < LETTERS)) return { cost: byName, times, own: true }
  if (placeIn(around, word) !== -1) return { cost: AROUND, times, own: times > 0 }
  return times > 0 ? { cost: IN_THE_TEXT + (isThere ? 0 : ANOTHER_WORD), times, own: true } : null
}

type Fit = { entry: HelpEntry; missing: number; worth: number; cost: number; times: number }

const byFit = (a: Fit, b: Fit): number =>
  b.worth - a.worth || a.cost - b.cost || b.entry.near - a.entry.near || b.times - a.times

/** The places with any of the words, one of them at least their own. A word is worth more when few places have it. */
const fitsOf = (entries: readonly HelpEntry[], { whole, words }: Query, loose: boolean): Fit[] => {
  const found = words.map((word) => {
    const hits = entries.map((entry) => hitOf(entry, word, loose))
    const places = hits.filter((hit) => hit?.own).length
    return { hits, worth: Math.log(entries.length / Math.max(1, places)) }
  })
  return entries.flatMap((entry, i) => {
    const has = found.flatMap(({ hits, worth }) => {
      const hit = hits[i] ?? null
      return hit === null ? [] : [{ ...hit, worth }]
    })
    if (!has.some(({ own }) => own)) return []
    const missing = words.length - has.length
    const apart = has.reduce((sum, { cost }) => sum + cost, 0)
    const together = missing === 0 && wordsIn(entry.said, whole).isThere ? IN_THE_TEXT : Infinity
    return [
      {
        entry,
        missing,
        worth: missing === 0 ? 0 : has.reduce((sum, { worth }) => sum + worth, 0),
        cost: Math.min(apart, together) + entry.behind,
        times: has.reduce((sum, { times }) => sum + times, 0),
      },
    ]
  })
}

/** What a search found, the closest first: `whole` of them have every word, the ones after them some. */
export type HelpFound = { entries: HelpEntry[]; whole: number }

const FEW = 5
const SOME = 10

/** The places of Help that answer a question. Where few have every word, those with some of the words follow; one word that is nowhere is looked for by its letters. */
export const findInHelp = (entries: readonly HelpEntry[], query: Query): HelpFound => {
  if (query.words.length === 0) return { entries: [], whole: 0 }
  const close = fitsOf(entries, query, false)
  const fits = close.length === 0 && query.words.length === 1 ? fitsOf(entries, query, true) : close
  const all = fits.filter((fit) => fit.missing === 0).toSorted(byFit)
  const some =
    all.length < FEW
      ? fits
          .filter((fit) => fit.missing > 0)
          .toSorted(byFit)
          .slice(0, SOME)
      : []
  return { entries: [...all, ...some].map((fit) => fit.entry), whole: all.length }
}

const BEFORE = 28
const A_SENTENCE = 72
const AT_LEAST = 90
const PIECE = 260

const startOfPiece = (text: string, at: number): number => {
  const before = text.lastIndexOf('. ', at - 1)
  const sentence = before === -1 ? 0 : before + 2
  const from = Math.min(at - BEFORE, text.length - AT_LEAST)
  return at - sentence <= A_SENTENCE || from <= sentence ? sentence : text.indexOf(' ', from) + 1
}

const firstHit = (text: string, { whole, words }: Query): number => {
  const folded = fold(text)
  const together = placeIn(folded, whole)
  const apart = words.map((word) => placeIn(folded, word)).filter((at) => at !== -1)
  if (together !== -1) return together
  return apart.length > 0 ? Math.min(...apart) : 0
}

const REST_OF_WORD = /^\p{L}{0,3}(?!\p{L})/u

/** The ranges up to the end of a word of which little is left, so that a mark does not stop before its last letters. */
const wholeWords = (text: string, ranges: readonly Range[]): Range[] =>
  ranges.map(([start, end]) => [start, end + (REST_OF_WORD.exec(text.slice(end, end + 4))?.[0].length ?? 0)])

/** What a result shows of a place: the piece of its text around the first hit, and the ranges of what was typed in its name and in that piece. */
export type HelpPiece = { piece: string; marks: Pick<Marks, 'label' | 'detail'> }

export const pieceOf = (query: Query, { label, text }: HelpEntry): HelpPiece => {
  const from = startOfPiece(text, firstHit(text, query))
  const starts = from === 0 || text.startsWith('. ', from - 2)
  const piece = `${starts ? '' : '…'}${text.slice(from, from + PIECE)}`
  const here = fold(`${label}\n${piece}`)
  const words = query.words.filter((word) => here.includes(word))
  if (words.length === 0) return { piece, marks: marksOf(query, { label, detail: piece }) }
  const marks = marksOf({ ...query, words }, { label, detail: piece })
  return {
    piece,
    marks: { label: wholeWords(label, marks.label), detail: wholeWords(piece, marks.detail) },
  }
}
