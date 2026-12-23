import { isPlainRecord } from '../../lib/record'
import { list, num, str, texts } from '../../model/read'
import { linkPages, pageKinds, panelCharts, type ExtensionLink, type ExtensionPanel } from './types'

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

/** The values of a pull request. */
export const prValues = (pr: {
  repo: string
  number: number
  branch: string
  head_sha: string
}): LinkValues => ({
  ...repoValues(pr.repo),
  number: pr.number,
  branch: pr.branch,
  sha: pr.head_sha,
})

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
