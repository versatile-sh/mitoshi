import { parseAnsi } from '../../lib/ansi'
import type { StepView } from '../../model/types'

export type LoggedStep = Pick<StepView, 'number' | 'name'> &
  Partial<Pick<StepView, 'conclusion' | 'started_at' | 'completed_at'>>

/** What a step ran: the lines of its script, an action, which has none, or nothing the log can tell. */
export type StepCommand =
  | { kind: 'command'; text: string }
  | { kind: 'action'; name: string }
  | { kind: 'unknown' }

type Block = { title: string; body: string[]; at: number }

const STAMP = /^(\d{4}-\d\d-\d\dT[\d:.]+Z) ?/
const GROUP = '##[group]'
const END = '##[endgroup]'
const RUN = 'Run '
const SHELL = 'shell: '
const POST = 'Post '
const PINNED = /^(?:docker:\/\/|[\w.-]+\/[\w./-]+@)/
const LOCAL = /^\.{1,2}\/\S*$/
const OWN = './.github/actions/'
const AROUND: ReadonlySet<string> = new Set([
  'Set up job',
  'Initialize containers',
  'Stop containers',
  'Complete job',
])
const SECOND_MS = 1000

const plain = (line: string): string =>
  parseAnsi(line)
    .map((run) => run.text)
    .join('')

const blocksOf = (log: string): Block[] => {
  const blocks: Block[] = []
  let inside = 0
  let open: Block | null = null
  for (const raw of log.split('\n')) {
    const stamp = STAMP.exec(raw)
    const line = (stamp ? raw.slice(stamp[0].length) : raw).replace(/\r$/, '')
    if (line.startsWith('##[start-action ')) inside += 1
    else if (line.startsWith('##[end-action ')) inside = Math.max(0, inside - 1)
    else if (line.startsWith(GROUP)) {
      open = { title: line.slice(GROUP.length).trim(), body: [], at: Date.parse(stamp?.[1] ?? '') }
      if (inside === 0) blocks.push(open)
    } else if (line.startsWith(END)) open = null
    else open?.body.push(plain(line))
  }
  return blocks
}

const isMain = (step: Pick<LoggedStep, 'name' | 'conclusion'>, names: ReadonlySet<string>): boolean =>
  step.conclusion !== 'skipped' &&
  !AROUND.has(step.name) &&
  !(step.name.startsWith(POST) && names.has(step.name.slice(POST.length)))

const during = (block: Block, step: LoggedStep): boolean => {
  const from = Date.parse(step.started_at ?? '')
  const to = Date.parse(step.completed_at ?? '')
  return block.at >= from && block.at < to + SECOND_MS
}

const only = <T>(all: readonly T[]): T | undefined => (all.length === 1 ? all[0] : undefined)

const blockOf = (
  blocks: readonly Block[],
  steps: readonly LoggedStep[],
  step: LoggedStep,
): Block | undefined => {
  const names = new Set(steps.map((s) => s.name))
  const main = steps.filter((s) => isMain(s, names))
  if (!main.includes(step)) return undefined
  const same = main.filter((s) => s.name === step.name)
  const titled = blocks.filter((b) => b.title === step.name)
  if (titled.length > 0 && titled.length === same.length) return titled[same.indexOf(step)]
  const ran = blocks.filter((b) => b.title.startsWith(RUN))
  return ran.length === main.length ? ran[main.indexOf(step)] : only(ran.filter((b) => during(b, step)))
}

const scriptOf = ({ body }: Block): string => {
  const shell = body.findLastIndex((line) => line.startsWith(SHELL))
  return (shell === -1 ? body : body.slice(0, shell)).join('\n').trimEnd()
}

const isAction = (title: string, { body }: Block): boolean =>
  body[0] === 'with:' ||
  PINNED.test(title) ||
  (LOCAL.test(title) && !body.some((line) => line.startsWith(SHELL) || line === title))

const titleOf = (name: string): string => (name.startsWith(RUN) ? name.slice(RUN.length) : '')

const namesAction = (title: string): boolean =>
  PINNED.test(title) || (title.startsWith(OWN) && LOCAL.test(title))

/** Whether a step can have a script to copy: it ran, and it is neither one of GitHub's own nor named after an action. */
export const mayHaveScript = (
  step: Pick<StepView, 'name' | 'status' | 'conclusion'>,
  steps: readonly Pick<StepView, 'name'>[],
): boolean =>
  step.status === 'completed' &&
  isMain(step, new Set(steps.map((s) => s.name))) &&
  !namesAction(titleOf(step.name))

/** What the step with this number ran, read from the log of its job: GitHub prints the script of a step before its output. */
export const stepCommand = (log: string, steps: readonly LoggedStep[], number: number): StepCommand => {
  const step = steps.find((s) => s.number === number)
  const block = step && blockOf(blocksOf(log), steps, step)
  if (!block) return { kind: 'unknown' }
  const title = titleOf(block.title)
  if (isAction(title, block)) return { kind: 'action', name: title }
  const text = scriptOf(block) || title
  return text === '' ? { kind: 'unknown' } : { kind: 'command', text }
}
