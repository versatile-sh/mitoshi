import { placeOf } from '../../app/address'
import { href, isPage, parseRoute, repoOf, runHref, type RepoTab, type Route } from '../../app/route'

export type RunKey = { repo: string; id: number; attempt: number }

type Kinds =
  | { kind: 'run'; run: RunKey }
  | { kind: 'job'; run: RunKey; job: number }
  | { kind: 'step'; run: RunKey; job: number; step: number }
  | { kind: 'line'; run: RunKey; job: number; step: number | null; line: number }
  | { kind: 'test'; repo: string; test: string; run: RunKey | null }
  | { kind: 'pr'; repo: string; number: number }
  | { kind: 'file'; repo: string; number: number; file: string }
  | { kind: 'workflow'; repo: string; workflow: string }
  | { kind: 'repo'; repo: string; tab: RepoTab }
  | { kind: 'page' }

/** What a menu can belong to, as the address of the thing says it; `href` is that address. */
export type Thing = Kinds & { href: string }

/** The attribute a row that is no link carries to get the menu of what it shows: the address a link to it would have.
 * In the page of a run `inRun` writes it: `data-context={inRun({ job: job.id })}`. An empty one leaves the browser its own menu. */
export const CONTEXT = 'data-context'

/** The attribute that holds the address of a run around its jobs, on a page that is not the one of that run. */
export const CONTEXT_RUN = 'data-context-run'

const ANY = { repo: 'any/one', id: 1, attempt: 1 }

type Inside = { job: number; step?: number | undefined; line?: number | undefined }

/** A job of a run, one of its steps or a line of its log, as `data-context` takes it.
 * Without `run` it is the address without the run, which is then the one on screen. */
export const inRun = ({ job, step, line }: Inside, run?: RunKey): string => {
  const whole = runHref(run ?? ANY, {
    tab: 'jobs',
    job,
    ...(step ? { step } : {}),
    ...(line ? { line } : {}),
    ...(step || line ? { pane: 'logs' } : {}),
  })
  return run ? whole : whole.slice(whole.indexOf('?'))
}

const ofRun = (r: Extract<Route, { name: 'run' }>): Kinds => {
  const run = { repo: r.repo, id: r.id, attempt: r.attempt }
  if (r.tests?.test) return { kind: 'test', repo: r.repo, test: r.tests.test, run }
  if (!r.job) return { kind: 'run', run }
  if (r.line) return { kind: 'line', run, job: r.job, step: r.step ?? null, line: r.line }
  return r.step ? { kind: 'step', run, job: r.job, step: r.step } : { kind: 'job', run, job: r.job }
}

const kindOf = (r: Route): Kinds | null => {
  switch (r.name) {
    case 'run':
      return ofRun(r)
    case 'pr':
      return r.file
        ? { kind: 'file', repo: r.repo, number: r.number, file: r.file }
        : { kind: 'pr', repo: r.repo, number: r.number }
    case 'repo':
      return r.workflow
        ? { kind: 'workflow', repo: r.repo, workflow: r.workflow }
        : { kind: 'repo', repo: r.repo, tab: r.tab }
    case 'notfound':
      return null
    default: {
      if (r.name === 'e2e' && 'test' in r) return { kind: 'test', repo: r.repo, test: r.test, run: null }
      const repo = repoOf(r) ?? ('only' in r && r.only)
      return repo ? { kind: 'repo', repo, tab: 'overview' } : { kind: 'page' }
    }
  }
}

const RUN_PAGE = '/run/'

const whole = (address: string, here: string): string =>
  address.startsWith('?') && here.startsWith(RUN_PAGE) ? `${here.split('?')[0]}${address}` : address

/** What an address inside the app leads to, seen from the place on screen; null for one that leaves the app or leads nowhere. */
export const thingAt = (address: string, here = ''): Thing | null => {
  const to = whole(address, here)
  if (!isPage(to)) return null
  const kind = kindOf(parseRoute(to))
  return kind && { ...kind, href: to }
}

/** What the page on screen is about, whatever is open in it: a run, a pull request, a repository or a test; null for one that only lists things. */
export const aboutPage = (here: string): Thing | null => {
  const r = parseRoute(here)
  switch (r.name) {
    case 'run':
      return thingAt(runHref({ repo: r.repo, id: r.id, attempt: r.attempt }))
    case 'pr':
      return thingAt(href({ name: 'pr', repo: r.repo, number: r.number }))
    case 'repo':
      return thingAt(href({ name: 'repo', repo: r.repo, tab: 'overview' }))
    case 'e2e':
      return 'test' in r ? thingAt(href({ name: 'e2e', repo: r.repo, test: r.test })) : null
    default:
      return null
  }
}

/** A job, a step and a line belong to one attempt: where the address says only the latest one, they get the number it has now. */
export const ofAttempt = (thing: Thing, attempt = 0): Thing => {
  if (!('job' in thing) || thing.run.attempt > 0 || attempt === 0) return thing
  const at = parseRoute(thing.href)
  if (at.name !== 'run') return thing
  return { ...thing, run: { ...thing.run, attempt }, href: href({ ...at, attempt }) }
}

/** The part of an element the search reads, so that a test can hand in plain objects. */
export type Spot<T> = {
  localName: string
  parentElement: T | null
  classList: { contains: (name: string) => boolean }
  getAttribute: (name: string) => string | null
  querySelectorAll: (selector: string) => Iterable<T>
}

/** A thing with the element that names it and the one that is marked while its menu is open. */
export type Found<T> = { thing: Thing; at: T; mark: T }

const ROW_LINK = 'row-link'
const ROWS: ReadonlySet<string> = new Set(['tr', 'li', 'article'])
const FIELDS: ReadonlySet<string> = new Set(['textarea', 'select', 'video', 'audio'])
const PRESSED: ReadonlySet<string> = new Set(['checkbox', 'radio', 'button', 'submit', 'reset'])

const isField = <T extends Spot<T>>(el: T): boolean => {
  if (FIELDS.has(el.localName)) return true
  if (el.localName === 'input') return !PRESSED.has(el.getAttribute('type') ?? 'text')
  const editable = el.getAttribute('contenteditable')
  return editable !== null && editable !== 'false'
}

/** The name of the page on screen: its heading, or the end of the path in the top bar. */
const isTitle = <T extends Spot<T>>(el: T): boolean =>
  el.localName === 'h1' || (el.localName === 'span' && el.getAttribute('aria-current') === 'page')

const isRow = <T extends Spot<T>>(el: T): boolean => ROWS.has(el.localName) || el.classList.contains('stat')

const rowOf = <T extends Spot<T>>(el: T): T | null => {
  let at = el.parentElement
  while (at && !isRow(at)) at = at.parentElement
  return at
}

const linkIn = <T extends Spot<T>>(el: T): string | null => {
  const to = el.localName === 'a' ? el.getAttribute('href') : null
  return to && placeOf(to)
}

const addressIn = <T extends Spot<T>>(el: T): string | null => el.getAttribute(CONTEXT) ?? linkIn(el)

const linksIn = <T extends Spot<T>>(row: T, selector: string): T[] =>
  [...row.querySelectorAll(selector)].filter((link) => rowOf(link) === row)

const runAround = <T extends Spot<T>>(el: T): string | null => {
  for (let at: T | null = el; at; at = at.parentElement) {
    const run = at.getAttribute(CONTEXT_RUN)
    if (run !== null) return run
  }
  return null
}

const found = <T extends Spot<T>>(at: T, mark: T, here: string): Found<T> | null => {
  const thing = thingAt(addressIn(at) ?? '', runAround(at) ?? here)
  return thing && { thing, at, mark }
}

/** The only link of a line to one thing, where the line has no link of its own. Pages do not count, for a line is not about them, and an article is no line. */
const onlyLink = <T extends Spot<T>>(row: T, here: string): Found<T> | null => {
  if (row.localName === 'article') return null
  const all = linksIn(row, 'a').flatMap((link) => {
    const hit = found(link, link, here)
    return hit && hit.thing.kind !== 'page' ? [hit] : []
  })
  return all.length === 1 ? (all[0] ?? null) : null
}

/** The nearest thing around an element: a link or a `data-context` that holds it, what the page is about when it is the name of the page, else the link of the row it sits in, or the only one to a thing. Null in a field and where nothing is near. */
export const findThing = <T extends Spot<T>>(from: T, here = ''): Found<T> | null => {
  for (let el: T | null = from; el; el = el.parentElement) {
    if (isField(el)) return null
    if (addressIn(el) !== null)
      return found(el, (el.classList.contains(ROW_LINK) ? rowOf(el) : null) ?? el, here)
    if (isTitle(el)) {
      const thing = aboutPage(here)
      return thing && { thing, at: el, mark: el }
    }
    if (!isRow(el)) continue
    const [link] = linksIn(el, `a.${ROW_LINK}`)
    if (link) return found(link, el, here)
    const only = onlyLink(el, here)
    if (only) return only
  }
  return null
}

export type Box = { left: number; top: number; right: number; bottom: number }

/** Whether a point is on one of the boxes, such as those of the selected text. */
export const isOn = (boxes: Iterable<Box>, x: number, y: number): boolean => {
  for (const b of boxes) if (x >= b.left && x <= b.right && y >= b.top && y <= b.bottom) return true
  return false
}

type Press = { button: number; ctrlKey: boolean; pointerType?: string | undefined }

/** Whether a `contextmenu` came from the menu key or Shift+F10, which name no point, and not from a mouse, a pen or a finger. */
export const byKeyboard = (e: Press): boolean =>
  e.button !== 2 && !e.ctrlKey && e.pointerType !== 'touch' && e.pointerType !== 'pen'
