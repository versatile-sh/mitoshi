import { plural } from '../../lib/format'
import { eventLabel } from '../alerting/derive'
import {
  extensionKinds,
  type ExtensionDeed,
  type ExtensionInfo,
  type ExtensionKind,
  type ExtensionPart,
  type ExtensionState,
} from './types'

/** The name of the row of an extension in an address of Settings. */
export const extensionAt = (name: string): string => `x-${name}`

export const kindLabel: Record<ExtensionKind, { label: string; adds: string }> = {
  detector: { label: 'Detector', adds: 'Raises findings on a run, from a rule or a program.' },
  'test-reader': { label: 'Test reader', adds: 'Reads test results from a report of any format.' },
  sink: { label: 'Destination', adds: 'Sends a message to a tool by an HTTP request you describe.' },
  panel: { label: 'Panel', adds: 'Draws a chart on Home, a repository or a run.' },
  prices: { label: 'Prices', adds: 'Says what your own machines cost.' },
  link: {
    label: 'Link',
    adds: 'Opens another tool from a repository, a pull request, a run, a job or a test.',
  },
}

/** What an extension adds, as a count for each kind. */
export const addsText = (x: ExtensionInfo): string =>
  extensionKinds
    .map((k) => ({ k, n: x.adds.filter((a) => a.kind === k).length }))
    .filter(({ n }) => n > 0)
    .map(({ k, n }) => plural(n, kindLabel[k].label.toLowerCase(), k === 'prices' ? 'prices' : undefined))
    .join(', ')

/** What an extension did since the server started, in one line. */
export const didText = ({ did }: ExtensionInfo): string => {
  const parts = [
    did.runs > 0 ? `${plural(did.findings, 'finding')} in ${plural(did.runs, 'run')}` : '',
    did.messages > 0 ? plural(did.messages, 'message') : '',
    did.reports > 0 ? `${plural(did.results, 'result')} from ${plural(did.reports, 'report')}` : '',
    did.errors > 0 ? plural(did.errors, 'error') : '',
  ].filter(Boolean)
  return parts.length === 0 ? 'Nothing yet' : parts.join(', ')
}

const outcome: Partial<Record<ExtensionKind, string>> = {
  detector: 'finding',
  'test-reader': 'result',
  sink: 'message',
}

/** One thing an extension did, without its time and place. */
export const deedText = (d: ExtensionDeed): string =>
  d.error || `${plural(d.count, outcome[d.kind] ?? 'item')} in ${d.ms} ms`

/** What a part is called: its own title, or its name where the title says what it listens to or reads. */
export const partName = (p: ExtensionPart): string =>
  p.kind === 'sink' || p.kind === 'test-reader' ? p.id : p.title || p.id

/** What a part listens to or reads, as the end of its line; empty for one whose title is its name. */
export const partAbout = (p: ExtensionPart): string => {
  if (!p.title) return ''
  if (p.kind === 'sink') return `sends when ${p.title.split(', ').map(eventLabel).join(' or ')}`
  return p.kind === 'test-reader' ? `reads ${p.title}` : ''
}

/** Where a problem is: the file and its line; empty when it is in no file. */
export const placeText = (p: Pick<ExtensionInfo['problems'][number], 'file' | 'line'>): string =>
  p.file ? `${p.file}${p.line ? `:${p.line}` : ''}` : ''

/** The first characters of a digest, enough to compare two by eye. */
export const shortDigest = (digest: string): string => digest.replace(/^sha256:/, '').slice(0, 12)

/** The state of an extension that does not simply work, as a tag. */
export const stateLook: Partial<
  Record<ExtensionState, { tone: 'danger' | 'warn' | 'neutral'; text: string }>
> = {
  broken: { tone: 'danger', text: 'Broken' },
  refused: { tone: 'warn', text: 'Refused' },
  off: { tone: 'neutral', text: 'Off' },
}
