import { isPlainRecord } from '../../lib/record'
import { list, num, str, texts } from '../../model/read'
import {
  extensionKinds,
  linkPages,
  pageKinds,
  panelCharts,
  type ExtensionDeed,
  type ExtensionInfo,
  type ExtensionKind,
  type ExtensionLink,
  type ExtensionPanel,
} from './types'
import { plural } from '../../lib/format'

export type ExtensionParts = { panels: ExtensionPanel[]; links: ExtensionLink[] }

const none: ExtensionParts = { panels: [], links: [] }

const webAddress = /^https?:\/\//i

const among =
  <T extends string>(all: readonly T[]) =>
  (v: string): v is T =>
    all.some((x) => x === v)

const isPage = among(pageKinds)
const isLinkPage = among(linkPages)
const isChart = among(panelCharts)

/** The panels and links that extensions add, read from the key `extensions` of `/api/config`; a link that is no web address is left out. */
export const readParts = (from: unknown): ExtensionParts => {
  if (!isPlainRecord(from)) return none
  return {
    panels: list(from['panels']).map((p) => {
      const chart = str(p['chart'])
      return {
        id: str(p['id']),
        extension: str(p['extension']),
        title: str(p['title']),
        on: texts(p['on']).filter(isPage),
        chart: isChart(chart) ? chart : 'table',
        since_s: num(p['since_s']),
      }
    }),
    links: list(from['links'])
      .map((l) => ({
        id: str(l['id']),
        extension: str(l['extension']),
        title: str(l['title']),
        on: texts(l['on']).filter(isLinkPage),
        url: str(l['url']),
      }))
      .filter((l) => webAddress.test(l.url)),
  }
}

export type LinkValues = Record<string, string | number | null | undefined>

/** Writes values in the places of a link, each one escaped so that it stays inside its part of the address; null when a place has no value. */
export const fillLink = (url: string, values: LinkValues): string | null => {
  let whole = true
  const out = url.replace(/\{([a-z_]+)\}/g, (_, place: string) => {
    const v = values[place]
    if (v === undefined || v === null || v === '') whole = false
    return encodeURIComponent(String(v ?? ''))
  })
  return whole ? out : null
}

/** The values a repository, a run or anything in them gives to a link. */
export const repoValues = (repo: string): LinkValues => {
  const [owner = '', name = ''] = repo.split('/')
  return { repo, owner, name }
}

const instant = (name: string, at: string | null | undefined): LinkValues =>
  at ? { [`${name}_at`]: at, [`${name}_ms`]: Date.parse(at) } : {}

/** The values of a run. */
export const runValues = (run: {
  repo: string
  id: number
  attempt: number
  workflow?: string | undefined
  branch?: string | undefined
  sha?: string | undefined
  event?: string | undefined
  started_at?: string | null | undefined
  created_at?: string | undefined
  completed_at?: string | null | undefined
}): LinkValues => ({
  ...repoValues(run.repo),
  run_id: run.id,
  attempt: run.attempt,
  workflow: run.workflow,
  branch: run.branch,
  sha: run.sha,
  event: run.event,
  ...instant('started', run.started_at ?? run.created_at),
  ...instant('completed', run.completed_at),
})

export const kindLabel: Record<ExtensionKind, { label: string; adds: string }> = {
  detector: { label: 'Detector', adds: 'Raises findings on a run, from a rule or a program.' },
  'test-reader': { label: 'Test reader', adds: 'Reads test results from a report of any format.' },
  sink: { label: 'Sink', adds: 'Sends a message to a tool by an HTTP request you describe.' },
  panel: { label: 'Panel', adds: 'Draws a chart on Home, a repository or a run.' },
  prices: { label: 'Prices', adds: 'Says what your runners cost.' },
  link: { label: 'Link', adds: 'Opens another tool from a run, a job, a test or a pull request.' },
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
  return parts.length === 0 ? 'Nothing yet since the server started' : parts.join(', ')
}

const outcome: Partial<Record<ExtensionKind, string>> = {
  detector: 'finding',
  'test-reader': 'result',
  sink: 'message',
}

/** One thing an extension did, without its time and place. */
export const deedText = (d: ExtensionDeed): string =>
  d.error || `${plural(d.count, outcome[d.kind] ?? 'item')} in ${d.ms} ms`

/** The first characters of a digest, enough to compare two by eye. */
export const shortDigest = (digest: string): string => digest.replace(/^sha256:/, '').slice(0, 12)

export const stateLook: Record<
  ExtensionInfo['state'],
  { tone: 'ok' | 'danger' | 'warn' | 'neutral'; text: string }
> = {
  ok: { tone: 'ok', text: 'Works' },
  broken: { tone: 'danger', text: 'Broken' },
  refused: { tone: 'warn', text: 'Refused' },
  off: { tone: 'neutral', text: 'Off' },
}
