import { own } from '../../lib/own'
import table from './stacks.json'
import type { Framework } from './types'

/** A tool that runs tests: `unit` and `units` are its own words for what holds them, and `browser` says that it drives a browser. */
export type Stack = { name: string; unit: string; units: string; browser: boolean }

const known: Readonly<Record<string, Stack>> = table

/** Stands for every tool of a run together where one tool is named. */
export const ALL_TOOLS = 'all'

/** The tool with this id; one that is not known is named by its id and holds its tests in files. */
export const stackOf = (id: Framework): Stack =>
  own(known, id) ?? { name: id || 'Unknown tool', unit: 'file', units: 'files', browser: false }

/** The name of a tool. */
export const stackName = (id: Framework): string => stackOf(id).name

/** The text with a capital at its start. */
export const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

/** Words as a list in a sentence: `a, b and c`. */
export const listText = (words: readonly string[], last = 'and'): string =>
  words.length < 2 ? words.join('') : `${words.slice(0, -1).join(', ')} ${last} ${words.at(-1)}`

/** What holds the tests of these tools: their word when all share it, else a group. */
export const unitOf = (ids: readonly Framework[]): Pick<Stack, 'unit' | 'units'> => {
  const [first, ...rest] = ids.map(stackOf)
  return first && rest.every((s) => s.units === first.units) ? first : { unit: 'group', units: 'groups' }
}

/** What holds the tests of these tools by every word they have for it: `specs, packages and files`. */
export const unitsText = (ids: readonly Framework[]): string =>
  listText([...new Set(ids.map((id) => stackOf(id).units))])

/** The unit of these tools as a heading, `Spec` or `Package`. */
export const unitHead = (ids: readonly Framework[]): string => capital(unitOf(ids).unit)

const reports: Readonly<Record<string, string>> = {
  playwright: 'Upload the Playwright blob report (reporter: blob) for the full detail.',
  cypress: 'Add the result writer of the setup guide to cypress.config.js for the full detail.',
  go: 'Upload the output of go test -json for the full detail.',
  jest: 'Upload the JSON report of Jest for more detail.',
  vitest: 'Upload the JSON report of Vitest for more detail.',
  dotnet: 'Upload the TRX file of dotnet test for more detail.',
}

/** The way to a report with every fact, by the tool that wrote it; empty where no format of the tool has more. */
export const fullReport = (id: Framework): string => own(reports, id) ?? ''

/** Sentences as one text, without the empty ones. */
export const sentences = (...said: readonly string[]): string => said.filter(Boolean).join(' ')

type Limited = { framework: Framework; limited: boolean }

/** The report of a tool as the subject of a sentence: a browser suite with limited detail always comes from a JUnit file. */
export const reportName = ({ framework, limited }: Limited): string =>
  `The ${limited && stackOf(framework).browser ? 'JUnit file' : 'report'} of ${stackName(framework)}`

/** Why a fact of a run is absent and how to get it: a file with limited detail never carries it, another report left it out. */
export const fullReportFor = (run: Limited): string =>
  run.limited
    ? sentences(`${reportName(run)} does not carry this.`, fullReport(run.framework))
    : sentences(`${stackName(run.framework)} did not report this.`, fullReport(run.framework))

const cuts: Readonly<Record<string, RegExp>> = {
  package: /(?<=\/)/,
  file: /(?<=\/)/,
  spec: /(?<=\/)/,
  class: /(?<=[.\\/])/,
  module: /(?<=\.)/,
  crate: /(?<=::)/,
}

/** What the paths of a tool all start with, so that a narrow column can show the part that differs; of a single path it is everything before the last name. */
export const commonLead = (tool: Framework, paths: readonly string[]): string => {
  const by = own(cuts, stackOf(tool).unit)
  const [first, ...rest] = paths
  if (!by || !first) return ''
  let lead = first.split(by).slice(0, -1)
  for (const path of rest) {
    const parts = path.split(by).slice(0, -1)
    const at = lead.findIndex((part, i) => parts[i] !== part)
    if (at !== -1) lead = lead.slice(0, at)
  }
  return lead.join('')
}
