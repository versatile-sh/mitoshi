import { href, runHref, type Route } from '../../app/route'
import { shortRepo } from '../../lib/repo'
import { runIdLabel } from '../../lib/runName'
import { githubRoute } from '../../shell/githubLink'
import { entryOf, line, type Entry } from './entry'

/** From how many digits a number is the id of a run and no longer the number of something. */
const ID_DIGITS = 7

/** After everything that is known to exist. */
const GUESS = -100

const NUMBER = /^#?(\d{1,15})$/

/** The number a word stands for, null when it is no number. */
export const numberIn = (word: string): number | null => {
  const n = Number(NUMBER.exec(word)?.[1] ?? 0)
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

export const isRunId = (n: number): boolean => String(n).length >= ID_DIGITS

const unknownRun = (repo: string, id: number, org: string, to: string): Entry =>
  entryOf(
    {
      id: `run:${repo}#${id}`,
      label: `Run ${runIdLabel(id)}`,
      detail: shortRepo(repo, org),
      icon: 'workflow',
      kind: 'Run',
      to,
    },
    GUESS,
  )

const unknownPr = (repo: string, number: number, org: string): Entry =>
  entryOf(
    {
      id: `pr:${repo}#${number}`,
      label: `Pull request #${number}`,
      detail: shortRepo(repo, org),
      icon: 'pr',
      kind: 'Pull request',
      to: href({ name: 'pr', repo, number }),
    },
    GUESS,
  )

/** What a number may name in a repository, for when nothing that was read has it. */
export const guessOf = (n: number, repo: string, org: string): Entry =>
  isRunId(n) ? unknownRun(repo, n, org, runHref({ repo, id: n, attempt: 0 })) : unknownPr(repo, n, org)

type Finds = (id: string) => Entry | undefined

const toRoute = (entry: Entry, route: Route): Entry => ({
  ...entry,
  item: { ...entry.item, to: href(route) },
})

/** What a pasted address of GitHub leads to in Mitoshi, by its own name when `known` has it; null for any other text. */
export const linkEntry = (text: string, org: string, known: Finds): Entry | null => {
  const route = githubRoute(text)
  switch (route?.name) {
    case 'run': {
      const { repo, id, job } = route
      const entry = known(`run:${repo}#${id}`) ?? unknownRun(repo, id, org, href(route))
      const inJob = job ? { detail: line(entry.item.detail, `job ${job}`) } : {}
      return toRoute({ ...entry, item: { ...entry.item, ...inJob } }, route)
    }
    case 'pr':
      return known(`pr:${route.repo}#${route.number}`) ?? unknownPr(route.repo, route.number, org)
    case 'repo': {
      const entry =
        known(`repo:${route.repo}`) ??
        entryOf({
          id: `repo:${route.repo}`,
          label: route.repo,
          icon: 'repo',
          kind: 'Repository',
          to: href(route),
        })
      return toRoute(
        route.tab === 'runs' ? { ...entry, item: { ...entry.item, detail: 'Runs' } } : entry,
        route,
      )
    }
    default:
      return null
  }
}
