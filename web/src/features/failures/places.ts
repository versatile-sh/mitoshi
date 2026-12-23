import { plural } from '../../lib/format'
import type { Cause } from './report'

/** Where a linter found something: the lines of one file, and what it said there. */
export type Place = { file: string; lines: number[]; said: string }

/** Places under what they share: `head` is their file or, when all say the same, what they say. */
export type PlaceGroup = { head: string; rows: { at: string; said: string }[] }

const WORKSPACE =
  /^(?:\/home\/runner\/work|\/Users\/runner\/work|\/__w|[A-Z]:\\a)[\\/][^\\/]+[\\/][^\\/]+[\\/]/

/** A file as its repository names it, without the folder a runner checks the code out to. */
export const fileInRepo = (file: string): string => file.replace(WORKSPACE, '')

const saidBy = ({ rule, title, message }: Cause): string => {
  const said = message || title
  return said.startsWith(`${rule}: `) ? said.slice(rule.length + 2) : said
}

const firstLine = (p: Place): number => p.lines[0] ?? 0

/** The places a rule was broken at, by file and line. One that several runs found has the lines of the first of them. */
export const placesOf = (hits: readonly { cause: Cause; lines: readonly number[] }[]): Place[] => {
  const places = new Map<string, Place>()
  for (const { cause, lines } of hits) {
    const file = fileInRepo(cause.file)
    const said = saidBy(cause)
    const id = `${file}\u0000${said}`
    if (!places.has(id)) places.set(id, { file, said, lines: lines.toSorted((a, b) => a - b) })
  }
  return [...places.values()].toSorted((a, b) => a.file.localeCompare(b.file) || firstLine(a) - firstLine(b))
}

/** How many places there are: every line is one, and so is a place whose line nobody named. */
export const countPlaces = (places: readonly Place[]): number =>
  places.reduce((n, p) => n + Math.max(1, p.lines.length), 0)

/** A rule of a linter by how many places broke it, with what it says when that is the same of all. */
export const ruleName = (rule: string, places: readonly Place[]): string => {
  const files = new Set(places.map((p) => p.file).filter(Boolean)).size
  const [said, ...others] = new Set(places.map((p) => p.said))
  const where = plural(countPlaces(places), 'place') + (files > 0 ? ` in ${plural(files, 'file')}` : '')
  return `${rule}, ${where}${said && others.length === 0 ? `: ${said}` : ''}`
}

/** A place as a linter writes it: the file and its lines. */
export const placeAt = ({ file, lines }: Place): string => [file, lines.join(', ')].filter(Boolean).join(':')

/** The places as a list that writes nothing twice. */
export const groupPlaces = (places: readonly Place[]): PlaceGroup[] => {
  const [first] = places
  if (first && places.every((p) => p.said === first.said))
    return [{ head: first.said, rows: places.map((p) => ({ at: placeAt(p), said: '' })) }]
  const groups = new Map<string, PlaceGroup>()
  for (const { file, lines, said } of places) {
    const group = groups.get(file) ?? { head: file, rows: [] }
    group.rows.push({ at: lines.join(', '), said })
    groups.set(file, group)
  }
  return [...groups.values()]
}
