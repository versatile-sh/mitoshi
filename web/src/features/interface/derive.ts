import { own } from '../../lib/own'
import { count, pct, plural } from '../../lib/format'
import { fixed } from '../../lib/prefs'
import type { Tone } from '../../ui'
import { isAsideNote, notesText, UNKNOWN } from '../e2e/derive'
import type { Shards } from '../e2e/types'
import {
  severities,
  type AccessProblem,
  type AccessRule,
  type ChangeState,
  type ControlRow,
  type Count,
  type Criterion,
  type PullRunInterface,
  type Severity,
  type SeverityCount,
  type SurfaceBase,
  type SurfaceFacts,
  type Unopened,
  type ViewRow,
} from './types'

/** The used part of some controls in percent, null when there are none. */
export const shareOf = (c: Count | null): number | null =>
  c && c.controls > 0 ? (100 * c.used) / c.controls : null

/** A share in words, with a decimal where a whole number would hide something: a small share, and one that is almost all. */
export const shareText = (v: number | null): string => {
  if (v === null) return UNKNOWN
  if ((v > 0 && v < 10) || (v > 99 && v < 100)) return pct(Math.min(v, 99.9), 1)
  return pct(v)
}

export const countText = (c: Count): string => `${count(c.used)} of ${plural(c.controls, 'control')}`

export type Move = { by: string; text: string; way: 'up' | 'down' }

/** How far a share moved from the base in points, null when nobody would see it. */
export const moveOf = (now: Count | null, before: Count | null | undefined): Move | null => {
  const [a, b] = [shareOf(now), shareOf(before ?? null)]
  if (a === null || b === null || Math.abs(a - b) < 0.05) return null
  const far = Math.abs(a - b)
  const by = fixed(far, far < 10 ? 1 : 0)
  return { by, text: `${by} points`, way: a > b ? 'up' : 'down' }
}

const roleWord: Record<string, string> = {
  textbox: 'text field',
  searchbox: 'search field',
  combobox: 'choice field',
  listbox: 'list to choose from',
  radio: 'radio button',
  spinbutton: 'number field',
  menuitem: 'menu item',
  menuitemcheckbox: 'menu item',
  menuitemradio: 'menu item',
  generic: 'tab stop without a role',
  gridcell: 'grid cell',
  columnheader: 'column header',
  rowheader: 'row header',
  separator: 'splitter',
}

/** The role of a control in plain words. */
export const roleText = (role: string): string => own(roleWord, role) ?? role

export const kinds = ['button', 'link', 'field', 'menu', 'other'] as const
export type Kind = (typeof kinds)[number]

export const kindLabel: Record<Kind, string> = {
  button: 'Buttons',
  link: 'Links',
  field: 'Fields',
  menu: 'Tabs and menus',
  other: 'Other',
}

const FIELDS = new Set([
  'textbox',
  'searchbox',
  'combobox',
  'listbox',
  'checkbox',
  'radio',
  'switch',
  'slider',
  'spinbutton',
])

export const kindOf = (role: string): Kind => {
  if (role === 'button' || role === 'link') return role
  if (FIELDS.has(role)) return 'field'
  return role === 'tab' || role === 'tree' || role.startsWith('menuitem') ? 'menu' : 'other'
}

const isParameter = (part: string): boolean => part.startsWith(':')

const wordsOf = (part: string): string => part.replaceAll(/[-_+]+/g, ' ').trim()

const choiceText = (pair: string): string => {
  const [key = '', value = ''] = pair.split('=')
  if (value === '' || value === 'true' || isParameter(value)) return wordsOf(key)
  return /\p{L}/u.test(value) ? wordsOf(value) : `${wordsOf(key)} ${value}`
}

/** What the address of a view says in words, `run, tests, interface`. What changes from one page to the next is left out, unless it ends the path and alone tells the view from its list: `orders :id`. */
export const viewWords = (view: string): string => {
  const [route = '', query = ''] = view.replace(/^#!?/, '').split('?')
  const steps = route.split('/').filter(Boolean)
  const choices = query.split('&').filter(Boolean).map(choiceText)
  const kept = steps.filter((s) => !isParameter(s)).map(wordsOf)
  const path = kept.length > 0 ? kept.join(', ') : steps.length > 0 ? 'page' : 'start page'
  const last = steps.at(-1)
  const end = choices.length === 0 && last !== undefined && isParameter(last) ? ` ${last}` : ''
  return [path + end, ...choices].join(', ')
}

const landmarkWord: Record<string, string> = {
  banner: 'the header',
  navigation: 'the navigation',
  complementary: 'the side',
  contentinfo: 'the footer',
  shared: 'a part that views share',
}

/** The dialog, menu or popover that a control is in, empty for one that stands on the page itself. */
export const layerOf = ({ in: place }: Pick<ControlRow, 'in'>): string =>
  place && own(landmarkWord, place) === undefined ? place : ''

const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

const startsWithHost = (view: string): boolean => /^[^/#?]*\./.test(view)

/** The name of a view in every list, made of what tells its address from the others: `Run, tests, interface`. */
export const viewTitle = (view: string): string =>
  startsWithHost(view) ? viewWords(view) : capital(viewWords(view))

/** What a layer is called: its kind, and its name when it has one. */
export const layerText = (layer: string): string => {
  const [kind = '', ...name] = layer.split(' ')
  const word = kind === 'alertdialog' ? 'dialog' : kind
  return capital([word, ...name].join(' '))
}

export const placeText = ({ in: place }: Pick<ControlRow, 'in'>): string =>
  place ? (own(landmarkWord, place) ?? layerText(place)) : 'the page'

/** What a control is called: its name, else where it leads, its test id or its place in the page. */
export const controlTitle = (c: Pick<ControlRow, 'name' | 'to' | 'test_id' | 'selector'>): string =>
  c.name || c.to || c.test_id || c.selector || 'Without a name'

export const marks = ['used', 'unused'] as const
export type Mark = (typeof marks)[number]

export const markOf = (c: Pick<ControlRow, 'tests'>): Mark => (c.tests > 0 ? 'used' : 'unused')

export const markLabel: Record<Mark, string> = { used: 'Used by a test', unused: 'Not used by a test' }

export const controlFilters = ['unused', 'new', 'lost', 'used'] as const
/** Which controls a list is narrowed to. */
export type ControlFilter = (typeof controlFilters)[number]

export const controlFilterLabel: Record<ControlFilter, string> = {
  unused: 'Not used',
  new: 'New',
  lost: 'Lost its test',
  used: 'Used',
}

const passes: Record<ControlFilter, (c: ControlRow) => boolean> = {
  unused: (c) => c.tests === 0,
  new: (c) => c.state === 'new',
  lost: (c) => c.lost,
  used: (c) => c.tests > 0,
}

const need = (c: ControlRow): number => (c.tests > 0 ? 3 : c.state === 'new' ? 0 : c.lost ? 1 : 2)

/** Controls from the one that needs a test most: new without one, then those that lost theirs, then the unused, then the used. */
export const byNeed = <T extends ControlRow>(controls: readonly T[]): T[] =>
  controls.toSorted((a, b) => need(a) - need(b))

export const placeFilters = ['shared', 'layer', 'page'] as const
export type PlaceFilter = (typeof placeFilters)[number]

export const placeFilterLabel: Record<PlaceFilter, string> = {
  shared: 'Shared by views',
  layer: 'In a dialog or menu',
  page: 'On one view',
}

const placeOf = (c: ControlRow): PlaceFilter => (c.view === '' ? 'shared' : layerOf(c) ? 'layer' : 'page')

/** The choices of each filter that some control has. */
export const controlFacets = (controls: readonly ControlRow[]) => ({
  state: controlFilters.filter((s) => controls.some(passes[s])),
  kind: kinds.filter((k) => controls.some((c) => kindOf(c.role) === k)),
  place: placeFilters.filter((p) => controls.some((c) => placeOf(c) === p)),
})

/** Problems of one rule, with the severity and the state that all of them have, or null when they differ. */
export type RuleGroup<T extends AccessProblem = AccessProblem> = {
  key: string
  problems: T[]
  severity: Severity | null
  state: ChangeState | null
}

const sameOf = <T, V>(list: readonly T[], of: (item: T) => V): V | null => {
  const [first] = list
  return first !== undefined && list.every((x) => of(x) === of(first)) ? of(first) : null
}

/** Problems by their rule, in the order in which each rule comes first: a list with the new and the worst on top keeps them there. */
export const byRule = (problems: readonly AccessProblem[]): RuleGroup[] => {
  const groups = new Map<string, AccessProblem[]>()
  for (const p of problems) {
    const key = `${p.tool} ${p.rule}`
    const same = groups.get(key)
    if (same) same.push(p)
    else groups.set(key, [p])
  }
  return [...groups].map(([key, found]) => ({
    key,
    problems: found,
    severity: sameOf(found, (p) => p.severity),
    state: sameOf(found, (p) => p.state),
  }))
}

const has = (want: readonly string[] | undefined, value: string): boolean =>
  !want?.length || want.includes(value)

const finds = (q: string | undefined, texts: readonly string[]): boolean => {
  const words = (q ?? '').trim().toLowerCase().split(/\s+/).filter(Boolean)
  const all = texts.join(' ').toLowerCase()
  return words.every((w) => all.includes(w))
}

export type ControlQuery = {
  state?: string[] | undefined
  kind?: string[] | undefined
  place?: string[] | undefined
  q?: string | undefined
}

/** Whether a control passes the filters; several states are one of them, not all of them. */
export const matchesControl = (c: ControlRow, f: ControlQuery): boolean =>
  (!f.state?.length || controlFilters.some((s) => f.state?.includes(s) && passes[s](c))) &&
  has(f.kind, kindOf(c.role)) &&
  has(f.place, placeOf(c)) &&
  finds(f.q, [c.name, c.to, c.test_id, c.selector, c.role, roleText(c.role), c.view, c.in])

export type ProblemQuery = {
  severity?: string[] | undefined
  rule?: string[] | undefined
  state?: string[] | undefined
  q?: string | undefined
}

export const matchesProblem = (p: AccessProblem, title: string, f: ProblemQuery): boolean =>
  has(f.severity, p.severity ?? '') &&
  has(f.rule, p.rule) &&
  has(f.state, p.state ?? '') &&
  finds(f.q, [title, p.rule, p.name, p.role, p.selector, ...p.places.map((x) => x.view)])

/** Views from the one that needs a test most: new controls without a test first, then the smallest share, then the most controls. */
export const worstViews = (views: readonly ViewRow[]): ViewRow[] =>
  views.toSorted(
    (a, b) =>
      (b.untested ?? 0) - (a.untested ?? 0) ||
      (shareOf(a) ?? 101) - (shareOf(b) ?? 101) ||
      b.controls - a.controls ||
      a.view.localeCompare(b.view),
  )

export const matchesView = (view: string, q: string | undefined): boolean => finds(q, [view, viewTitle(view)])

export const linkedFrom = ({ from }: Unopened): string =>
  from.length === 0
    ? 'A link leads there'
    : `Linked from ${viewTitle(from[0] ?? '')}${from.length > 1 ? ` and ${plural(from.length - 1, 'more view')}` : ''}`

type SeverityLook = { label: string; tone: Tone }

const severityLook: Record<Severity, SeverityLook> = {
  critical: { label: 'Critical', tone: 'danger' },
  serious: { label: 'Serious', tone: 'danger' },
  error: { label: 'Error', tone: 'danger' },
  moderate: { label: 'Moderate', tone: 'warn' },
  warning: { label: 'Warning', tone: 'warn' },
  minor: { label: 'Minor', tone: 'neutral' },
  notice: { label: 'Notice', tone: 'neutral' },
}

/** The word of a severity and its colour; a problem that the tool did not rate says so. */
export const severityOf = (s: Severity | null): SeverityLook =>
  s === null ? { label: 'Not rated', tone: 'neutral' } : severityLook[s]

/** The severities that some problems or rules have, worst first. */
export const severitiesIn = (rated: readonly { severity: Severity | null }[]): Severity[] =>
  severities.filter((s) => rated.some((r) => r.severity === s))

export const sumOf = (total: readonly SeverityCount[]): number => total.reduce((n, s) => n + s.count, 0)

export const severityCounts = (total: readonly SeverityCount[]): string =>
  total.map((s) => `${count(s.count)} ${severityOf(s.severity).label.toLowerCase()}`).join(', ')

type StateLook = { label: string; tone: Tone; tip: string }

const stateLook: Record<ChangeState, StateLook> = {
  new: { label: 'New', tone: 'danger', tip: 'The base run checked this view and did not find it.' },
  known: { label: 'Known', tone: 'neutral', tip: 'The base run has it too.' },
  unknown: {
    label: 'Not compared',
    tone: 'neutral',
    tip: 'The base run did not check this view, so nobody can tell if it is new.',
  },
}

/** Says if a problem is new, known or could not be compared; null without a base. */
export const stateOf = (s: ChangeState | null): StateLook | null => (s === null ? null : stateLook[s])

/** What a rule says about itself; a problem of the base run may be of a rule that found nothing here, and then only its id is known. */
export type RuleTexts = Pick<AccessRule, 'title' | 'wcag' | 'help_url'>

/** Finds the texts of the rule of a problem. */
export const ruleTexts = (rules: readonly AccessRule[]) => {
  const known = new Map(rules.map((r) => [`${r.tool} ${r.id}`, r]))
  return ({ rule, tool }: Pick<AccessProblem, 'rule' | 'tool'>): RuleTexts =>
    known.get(`${tool} ${rule}`) ?? { title: rule, wcag: [], help_url: '' }
}

/** What an element with a problem is called: its role and its name, else its place in the page. */
export const elementText = ({
  role,
  name,
  selector,
}: Pick<AccessProblem, 'role' | 'name' | 'selector'>): string =>
  name
    ? `${role ? roleText(role) : 'element'} “${name}”`
    : selector || (role ? roleText(role) : 'the page itself')

export const criterionText = ({ number, name, level }: Criterion): string =>
  [number, name, level && `(level ${level})`].filter(Boolean).join(' ')

/** The success criteria of a rule, short, for a row. */
export const criteriaOf = (rule: Pick<AccessRule, 'wcag'>): string =>
  rule.wcag.map((w) => [w.number, w.level].filter(Boolean).join(' ')).join(', ')

const missingShards = (shards: Shards | null): string => {
  if (!shards?.missing.length) return ''
  const { missing, total } = shards
  return `${missing.length === 1 ? 'Shard' : 'Shards'} ${missing.join(', ')} of ${total} left no file about the interface.`
}

/** Whether the run still goes, so that every number can grow. */
export const isGoing = ({ gaps }: Pick<SurfaceFacts, 'gaps'>): boolean => gaps.includes('still_running')

/** What may hide something from an answer about a run, one sentence each; `lacking` says that a part of it is missing. */
export type Doubts = { lacking: boolean; said: string[] }

/** What a reader has to know of the numbers of a run, what is missing first. */
export const doubtsOf = ({ gaps, notes }: SurfaceFacts, shards: Shards | null = null): Doubts => {
  const lacks = [missingShards(shards), ...notesText(notes.filter((n) => !isAsideNote(n.reason)))]
  const asides = [
    gaps.includes('failed_tests')
      ? 'Some tests failed. A test that fails may stop before it used or checked everything.'
      : '',
    ...notesText(notes.filter((n) => isAsideNote(n.reason))),
  ]
  return { lacking: lacks.some(Boolean), said: [...lacks, ...asides].filter(Boolean) }
}

/** Why there is nothing to compare a run with. */
export const noBaseText = (why: string): string => {
  switch (why) {
    case 'no_run':
      return 'The base branch has no earlier run of this workflow.'
    case 'no_report':
      return 'No earlier run on the base branch left such files.'
    case 'unread':
      return 'The files of the earlier runs on the base branch could not be read.'
    default:
      return 'The earlier runs on the base branch could not be listed.'
  }
}

export const baseName = (b: Pick<SurfaceBase, 'run_number' | 'run_id'>): string =>
  b.run_number > 0 ? `run #${b.run_number}` : `run ${b.run_id}`

export type PullLine = { text: string; tone: Tone; compared: boolean }

type Told = { count: number; one: string; rest: string; none: string }

const toldOf = ({ change, accessibility }: PullRunInterface): Told[] => [
  ...(change
    ? [
        {
          count: change.untested,
          one: 'new control',
          rest: ' without a test',
          none: 'no new control without a test',
        },
        { count: change.lost, one: 'control', rest: ' lost the last test', none: '' },
      ]
    : []),
  ...(accessibility
    ? [
        {
          count: accessibility.fresh,
          one: 'new accessibility problem',
          rest: '',
          none: 'no new accessibility problem',
        },
      ]
    : []),
]

/** What a run of a pull request did to the interface in one sentence, or what it is like now when there is nothing to compare with; null when the run left no files about it. */
export const pullLine = (r: PullRunInterface): PullLine | null => {
  const told = toldOf(r)
  const some = told.filter((t) => t.count > 0)
  if (some.length > 0)
    return {
      text: some.map((t) => `${plural(t.count, t.one)}${t.rest}`).join(', '),
      tone: 'warn',
      compared: true,
    }
  if (told.length > 0)
    return { text: capital(told.flatMap((t) => t.none || []).join(', ')), tone: 'ok', compared: true }
  if (r.total === null && r.problems === null) return null
  const now = [
    r.total ? `${shareText(shareOf(r.total))} of the controls in use` : '',
    r.problems === null ? '' : plural(r.problems, 'accessibility problem'),
  ]
  return { text: now.filter(Boolean).join(', '), tone: 'neutral', compared: false }
}
