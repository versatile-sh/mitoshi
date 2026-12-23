import { openingProblem } from './opening'
import type { Access, BindingRow } from './types'

/** What a person changed in the lines and did not save: the saved ones by what they said, and the new ones. */
export type LinesDraft = {
  edits: Readonly<Record<string, BindingRow | null>>
  added: readonly BindingRow[]
}

export const noEdits: LinesDraft = { edits: {}, added: [] }

export type Line = {
  key: string
  /** The number the server gives it, by which it names where a role came from; 0 while it is not saved. */
  at: number
  saved: BindingRow | null
  /** What it would say after saving; null when it would be gone. */
  now: BindingRow | null
}

const textOf = (b: BindingRow): string => JSON.stringify(b)

const keysOf = (rows: readonly BindingRow[]): string[] => {
  const seen = new Map<string, number>()
  return rows.map((row) => {
    const text = textOf(row)
    const nth = (seen.get(text) ?? 0) + 1
    seen.set(text, nth)
    return `${nth}:${text}`
  })
}

/** What the bar says when somebody else saved the lines first, with how many of the person's changes that cost. */
export const clashText = (lost: number): string =>
  lost === 0
    ? 'Somebody else saved the lines meanwhile. Yours are kept: look once more, then save.'
    : `Somebody else changed ${lost === 1 ? 'a line' : `${lost} lines`} that you changed too, and you see theirs. Anything else of yours is kept.`

/** The new lines and then the saved ones, each with what was changed in it. */
export const linesOf = (saved: readonly BindingRow[], draft: LinesDraft): Line[] => {
  const keys = keysOf(saved)
  return [
    ...draft.added.map((now, i) => ({ key: `new-${i}`, at: 0, saved: null, now })),
    ...saved.map((row, i) => {
      const key = keys[i] ?? ''
      return {
        key,
        at: i + 1,
        saved: row,
        now: Object.hasOwn(draft.edits, key) ? (draft.edits[key] ?? null) : row,
      }
    }),
  ]
}

/** True for a line that saving would change. */
export const isEdited = (line: Line): boolean => line.now !== line.saved

const isAboutTheSame = (a: BindingRow, b: BindingRow): boolean =>
  a.provider === b.provider && a.kind === b.kind && a.value === b.value

/** The draft on top of what somebody else saved meanwhile. A change to a line that is no longer there is gone: `lost` counts those, and `at` is the number of the first line that says something else about the same people now, or 0. */
export const onTopOf = (
  was: readonly BindingRow[],
  saved: readonly BindingRow[],
  draft: LinesDraft,
): { draft: LinesDraft; lost: number; at: number } => {
  const there = new Set(keysOf(saved))
  const gone = linesOf(was, { ...draft, added: [] }).filter((line) => isEdited(line) && !there.has(line.key))
  return {
    draft: {
      ...draft,
      edits: Object.fromEntries(Object.entries(draft.edits).filter(([key]) => there.has(key))),
    },
    lost: gone.length,
    at: saved.findIndex((row) => gone.some((line) => line.saved && isAboutTheSame(line.saved, row))) + 1,
  }
}

const newAt = (key: string): number => (key.startsWith('new-') ? Number(key.slice(4)) : -1)

/** The draft after one line says something else; null removes the line, and what is saved again is no change. */
export const withLine = (draft: LinesDraft, line: Line, now: BindingRow | null): LinesDraft => {
  const at = newAt(line.key)
  if (at >= 0)
    return {
      ...draft,
      added:
        now === null
          ? draft.added.filter((_, i) => i !== at)
          : draft.added.map((b, i) => (i === at ? now : b)),
    }
  const { [line.key]: _was, ...others } = draft.edits
  const same = now !== null && line.saved !== null && textOf(now) === textOf(line.saved)
  return { ...draft, edits: same ? others : { ...others, [line.key]: now } }
}

/** True for a new line that does not say yet who it is about. */
export const isUnfinished = (line: Line): boolean => line.saved === null && line.now?.value.trim() === ''

/** What a save did, with the numbers of the new lines, which stand at the end of the list. */
export const savedText = (total: number, added: number): string => {
  const place =
    added === 0 ? '' : added === 1 ? ` as line ${total}` : ` as lines ${total - added + 1} to ${total}`
  return `Saved${place}. People who are signed in get their new role within minutes.`
}

/** The whole list as it is after saving, the new lines at its end so that the others keep their numbers. */
export const savedAs = (lines: readonly Line[]): BindingRow[] =>
  [...lines.filter((l) => l.at > 0), ...lines.filter((l) => l.at === 0)].flatMap((l) =>
    l.now ? [l.now] : [],
  )

const shape: Record<BindingRow['kind'], (value: string) => string> = {
  group: () => '',
  github_team: (v) =>
    /^[^/\s]+\/[^/\s]+$/.test(v) ? '' : 'Write it as organization/team, as in acme/platform.',
  github_org: (v) => (/[/\s]/.test(v) ? 'Write the organization alone, as in acme.' : ''),
  email_domain: (v) => (/[@\s]/.test(v) ? 'Write the domain alone, as in acme.com.' : ''),
}

export type LineProblem = { at: 'provider' | 'value' | 'opening'; text: string }

/** What still keeps a line from being saved; null when it is fine or would be removed. */
export const lineProblem = (
  now: BindingRow | null,
  access: Pick<Access, 'providers' | 'appReads'>,
): LineProblem | null => {
  if (!now) return null
  if (!access.providers.some((p) => p.id === now.provider))
    return {
      at: 'provider',
      text: `This server has no provider ${now.provider || 'chosen'}. Choose another one.`,
    }
  const value = now.value.trim()
  const text = value === '' ? 'Say who it is about.' : shape[now.kind](value)
  if (text) return { at: 'value', text }
  const opening = openingProblem(now, access.appReads)
  return opening ? { at: 'opening', text: opening } : null
}
