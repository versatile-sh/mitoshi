import type { RunKey } from '../../api/api'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { titleOf, type RunForAI } from './derive'
import { errorParts, plain } from './errorText'
import type { E2EAttempt, E2EError, E2EHistory, E2ETest, JiraProject, PastResult } from './types'

/** What an issue says about a test; the error and the history are absent when the reader may not see them or the server has none. */
export type IssueFacts = {
  run: RunForAI
  test: E2ETest
  error: E2EError | undefined
  history: Pick<E2EHistory, 'first_failing' | 'test'> | undefined
  page: string
}

type Room = { lines: number; chars: number; name: number }

const WHOLE: Room = { lines: 60, chars: 6000, name: 300 }

const ROOMS: readonly Room[] = [
  { lines: 20, chars: 1600, name: 200 },
  { lines: 12, chars: 900, name: 200 },
  { lines: 8, chars: 600, name: 160 },
  { lines: 5, chars: 400, name: 120 },
  { lines: 3, chars: 200, name: 80 },
  { lines: 1, chars: 80, name: 40 },
  { lines: 0, chars: 0, name: 15 },
]

/** The most characters of an address, encoded once more as a login page repeats it, that still come back after the login. */
export const LONGEST_ADDRESS = 6000

const TITLE = 200

const cut = (text: string, limit: number): string => {
  const letters = Array.from(text)
  return letters.length > limit ? `${letters.slice(0, limit).join('').trimEnd()}…` : text
}

const longestTicks = (text: string): number =>
  (text.match(/`+/g) ?? []).reduce((most, run) => Math.max(most, run.length), 0)

const code = (text: string): string => {
  const ticks = '`'.repeat(longestTicks(text) + 1)
  const pad = /^`|`$/.test(text) ? ' ' : ''
  return `${ticks}${pad}${text}${pad}${ticks}`
}

const fence = (text: string): string => {
  const ticks = '`'.repeat(Math.max(3, longestTicks(text) + 1))
  return `${ticks}text\n${text}\n${ticks}`
}

type Thrown = { lines: string[]; place: string }

const thrown = (error: E2EError | undefined): Thrown | undefined => {
  if (!error) return undefined
  const { message, place } = errorParts(error)
  const text = plain(message).trim()
  return { lines: text ? text.split('\n') : [], place }
}

type Excerpt = { said: string; text: string }

const excerpt = ({ lines, place }: Thrown, room: Room, name: (text: string) => string): Excerpt => {
  const at = place ? `, thrown at ${name(place)}` : ''
  if (lines.length === 0) return { said: `The report has no text for the error${at}.`, text: '' }
  const head = lines.slice(0, room.lines).join('\n')
  const text = cut(head, room.chars).trimEnd()
  const shown = text ? text.split('\n').length : 0
  const size = plural(lines.length, 'line')
  if (shown === 0) return { said: `The error${at && `${at},`} has ${size}. The run has it.`, text }
  if (shown === lines.length && text === head) return { said: `The error${at}:`, text }
  if (shown === lines.length) return { said: `The start of the error${at}. The run has the rest:`, text }
  return { said: `The first ${shown} of the ${size} of the error${at}. The run has the rest:`, text }
}

type Row = readonly [label: string, value: string]

const filled = (rows: readonly Row[]): Row[] => rows.filter(([, value]) => value !== '')

const runName = (workflow: string | undefined, number: number | undefined): string =>
  [workflow, number ? `#${number}` : ''].filter(Boolean).join(' ')

const sinceText = (r: PastResult, name: (text: string) => string): string =>
  [
    [r.sha, r.branch ? `on ${name(r.branch)}` : ''].filter(Boolean).join(' '),
    r.at.slice(0, 10),
    r.workflow ? name(runName(r.workflow, r.run_number)) : '',
  ]
    .filter(Boolean)
    .join(', ')

const oftenText = ({ test: t }: Pick<E2EHistory, 'test'>): string =>
  t.runs < 2
    ? 'no other run of it is stored'
    : [
        `failed in ${t.failed} of its last ${t.runs} runs`,
        t.flaky ? `passed on a retry in ${t.flaky} of them` : '',
      ]
        .filter(Boolean)
        .join(', ')

type Words = {
  title: string
  lead: string
  facts: Row[]
  links: Row[]
  error: Excerpt | undefined
  clipped: boolean
}

const wordsOf = (
  f: IssueFacts,
  error: Thrown | undefined,
  room: Room,
  quote: (text: string) => string,
): Words => {
  const cuts: string[] = []
  const short = (text: string): string => {
    const whole = plain(text).replace(/\s+/g, ' ').trim()
    const kept = cut(whole, room.name)
    if (kept !== whole) cuts.push(kept)
    return kept
  }
  const name = (text: string | undefined): string => (text?.trim() ? quote(short(text)) : '')
  const { test, run, history } = f
  const flaky = test.outcome === 'flaky'
  const title = test.title_path.join(' › ') || titleOf(test)
  return {
    title: cut(`${flaky ? 'Flaky browser test' : 'Browser test fails'}: ${short(title)}`, TITLE),
    lead: `The browser test ${name(title)} ${flaky ? 'failed and then passed on a retry of the same run' : 'failed'}.`,
    facts: filled([
      ['Spec', name(`${test.spec}${test.line ? `:${test.line}` : ''}`)],
      ['Project', name(test.project)],
      ['Workflow', name(runName(run.workflow, run.number))],
      ['Branch', name(run.branch)],
      ['Commit', run.sha ?? ''],
      ['Failing since', history?.first_failing ? sinceText(history.first_failing, name) : ''],
      ['How often', history ? oftenText(history) : ''],
    ]),
    links: filled([
      ['Run', safeHref(run.url) ?? ''],
      ['Test in Mitoshi', f.page],
    ]),
    error: error && excerpt(error, room, name),
    clipped: cuts.length > 0,
  }
}

const CLIPPED = 'The names that end with … were cut to fit here.'

const row = ([label, value]: Row): string => `${label}: ${value}`

const markdown = (w: Words): string =>
  [
    w.lead,
    [...w.facts, ...w.links].map((r) => `- ${row(r)}`).join('\n'),
    w.error?.said ?? '',
    w.error?.text ? fence(w.error.text) : '',
    w.clipped ? CLIPPED : '',
  ]
    .filter(Boolean)
    .join('\n\n')

const jiraText = (w: Words): string => {
  const verbatim = [w.lead, ...w.facts.map(row), ...(w.error ? ['', w.error.said, w.error.text] : [])]
    .join('\n')
    .trimEnd()
    .replace(/\{(?=\s*noformat)/gi, '{ ')
  return ['{noformat}', verbatim, '{noformat}', ...w.links.map(row), ...(w.clipped ? [CLIPPED] : [])].join(
    '\n',
  )
}

/** The title and the text of an issue about a test, as Markdown and without the limit of an address. */
export const issueMarkdown = (f: IssueFacts): string => {
  const words = wordsOf(f, thrown(f.error), WHOLE, code)
  return `# ${words.title}\n\n${markdown(words)}`
}

const fits = (address: string): boolean => encodeURIComponent(address).length <= LONGEST_ADDRESS

const longestThatFits = (build: (room: Room) => string): string => {
  let address = ''
  for (const room of ROOMS) {
    address = build(room)
    if (fits(address)) break
  }
  return address
}

/** The address of a new issue on GitHub with its title and text filled in; the error is cut first, then the names, until the address fits. */
export const githubIssue = (f: IssueFacts): string => {
  const error = thrown(f.error)
  return longestThatFits((room) => {
    const words = wordsOf(f, error, room, code)
    const query = new URLSearchParams({ title: words.title, body: markdown(words) })
    return `https://github.com/${f.run.repo}/issues/new?${query.toString()}`
  })
}

/** The address of the create form of a Jira project with its summary and description filled in, cut like the one of GitHub. */
export const jiraIssue = (f: IssueFacts, jira: JiraProject): string => {
  const error = thrown(f.error)
  return longestThatFits((room) => {
    const words = wordsOf(f, error, room, (text) => text)
    const query = new URLSearchParams({
      pid: `${jira.project}`,
      issuetype: `${jira.issue_type}`,
      summary: words.title,
      description: jiraText(words),
    })
    return `${jira.site}/secure/CreateIssueDetails!init.jspa?${query.toString()}`
  })
}

const LOOPBACK = new Set(['localhost', '127.0.0.1', '[::1]'])

/** The address of a test of a run that others can open too; empty for a server that only this machine reaches. */
export const sharedPage = (
  run: RunKey,
  test: string,
  at: Pick<Location, 'origin' | 'pathname' | 'hostname'>,
): string =>
  LOOPBACK.has(at.hostname)
    ? ''
    : `${at.origin}${at.pathname}${runHref(run, { tab: 'tests', tests: { test } })}`

/** The error an issue shows: the first one of the last attempt that has any. */
export const issueError = (attempts: readonly E2EAttempt[]): E2EError | undefined =>
  attempts.findLast((a) => a.errors.length > 0)?.errors[0]
