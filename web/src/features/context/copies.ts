import { linkTo } from '../../app/address'
import type { JobView, RunView } from '../../model/types'
import type { Failure } from '../diagnosis/types'
import type { E2ECauses } from '../e2e/types'
import { parseLog } from '../joblog/parse'
import { resultsForAI } from '../run/resultsForAI'
import type { Held, TestFacts } from './held'
import type { CopyKind } from './items'
import { stepCommand } from './stepCommand'
import type { RunKey, Thing } from './target'
import { testCommand } from './testCommand'

/** The reads a copy may need when the page has not made them; each one rejects when it fails. */
export type Reads = {
  view: (run: RunKey) => Promise<RunView>
  causes: (run: RunKey) => Promise<E2ECauses>
  failures: (run: RunKey) => Promise<Failure[]>
  log: (run: RunKey, job: number, done: boolean) => Promise<string>
  test: (thing: Extract<Thing, { kind: 'test' }>) => Promise<TestFacts>
}

/** What a copy starts from: the thing, what is known of it and, for a line, its text. */
export type Source = { thing: Thing; held: Held; line: string }

const LOG_LINES = 200

const or = async <T>(read: Promise<T>, reason: string): Promise<T> => {
  try {
    return await read
  } catch {
    throw new Error(reason)
  }
}

const logOf = (run: RunKey, id: number, job: JobView | undefined, read: Reads): Promise<string> =>
  or(read.log(run, id, job?.status === 'completed'), 'The log of this job is not available')

const isOfJob = (job: number) => (f: Failure) => f.job_id === job || (f.job_ids ?? []).includes(job)

const said = ({ excerpt, message }: Failure): string => (excerpt?.length ? excerpt.join('\n') : message)

const failingLines = async (
  { thing: { run, job }, held }: { thing: Extract<Thing, { kind: 'job' }>; held: Held },
  read: Reads,
): Promise<string> => {
  const known = await read.failures(run).catch((): Failure[] => [])
  const texts = known.filter(isOfJob(job)).map(said).filter(Boolean)
  if (texts.length > 0) return texts.join('\n\n')
  const { lines } = parseLog(await logOf(run, job, held.job, read))
  const failing = lines.filter((l) => l.failing).slice(0, LOG_LINES)
  if (failing.length === 0) throw new Error('No failing lines found')
  return failing.map((l) => l.text).join('\n')
}

const commandOfStep = async (
  { thing: { run, job, step }, held }: { thing: Extract<Thing, { kind: 'step' }>; held: Held },
  read: Reads,
): Promise<string> => {
  const view = held.view ?? (await or(read.view(run), 'This run could not be read'))
  const known = view.jobs?.find((j) => j.id === job)
  const found = stepCommand(await logOf(run, job, known, read), known?.step_views ?? [], step)
  if (found.kind === 'command') return found.text
  throw new Error(found.kind === 'action' ? 'This step runs an action' : 'The log does not show its command')
}

/** A test with the fields its command and its quarantine need, read when no page has it. */
export const testOf = async (
  { thing, held }: { thing: Extract<Thing, { kind: 'test' }>; held: Held },
  read: Reads,
): Promise<TestFacts> => held.test ?? or(read.test(thing), 'This test could not be read')

const commandOfTest = (test: TestFacts): string => {
  const command = testCommand({ ...test, line: test.line ?? 0 })
  if (!command) throw new Error('No command runs this test alone')
  return command.text
}

const results = async (run: RunKey, held: Held, read: Reads): Promise<string> => {
  const { analysis } = held.view ?? (await or(read.view(run), 'This run could not be read'))
  const { repo, id, attempt } = analysis.run
  const own = { repo, id, attempt }
  const [failures, tests] = await Promise.all([
    read.failures(own).catch(() => undefined),
    read.causes(own).catch(() => undefined),
  ])
  return resultsForAI(analysis, { failures, tests })
}

const nothing = (): never => {
  throw new Error('Nothing to copy')
}

/** The full name of a test, as its page and its reports write it. */
export const testName = ({ title_path: titles, spec }: Pick<TestFacts, 'title_path' | 'spec'>): string =>
  titles.join(' › ') || spec

/** The text a copy item puts on the clipboard, at once when it is known. It throws a short reason when there is nothing to copy. */
export const copyOf = (what: CopyKind, from: Source, read: Reads): string | Promise<string> => {
  const { thing, held } = from
  switch (what) {
    case 'link':
      return linkTo(thing.href)
    case 'line':
      return from.line || nothing()
    case 'branch':
      return held.pr?.branch || nothing()
    case 'results':
      return thing.kind === 'run' ? results(thing.run, held, read) : nothing()
    case 'failing':
      return thing.kind === 'job' ? failingLines({ thing, held }, read) : nothing()
    case 'name':
      if (thing.kind === 'repo') return thing.repo
      if (thing.kind === 'file') return thing.file
      return thing.kind === 'test' ? testOf({ thing, held }, read).then(testName) : nothing()
    default:
      if (thing.kind === 'step') return commandOfStep({ thing, held }, read)
      return thing.kind === 'test' ? testOf({ thing, held }, read).then(commandOfTest) : nothing()
  }
}
