import { createContext, useContext } from 'react'
import { plural } from '../../lib/format'
import type { RepoSync } from '../../model/types'

/** A repository GitHub did not let Mitoshi read, and the name the server gives the reason. */
export type Refusal = { repo: string; problem: string }

/** Where the first reading of the followed repositories is: asking GitHub which ones there are, reading them, or refused for every one. `done` of `total` have answered; `blank` says that nothing can be shown yet. */
export type FirstRead = {
  state: 'listing' | 'reading' | 'refused'
  done: number
  total: number
  blank: boolean
  refusals: Refusal[]
}

type Facts = {
  syncs: readonly RepoSync[] | undefined
  listing: boolean
  unread: boolean
  known: number
}

const neverRead = (s: RepoSync): boolean => s.stored === 0 && s.synced_at === null

const waits = (s: RepoSync): boolean => s.syncing && neverRead(s)

/** The repositories whose last reading GitHub refused. */
export const refusalsOf = (syncs: readonly RepoSync[] | undefined): Refusal[] =>
  (syncs ?? []).flatMap((s) => (s.problem ? [{ repo: s.repo, problem: s.problem }] : []))

/** How many repositories need no first reading any more, whatever its outcome. */
export const answeredOf = (syncs: readonly RepoSync[]): number => syncs.filter((s) => !waits(s)).length

/** How far a reading is: a repository counts once when its runs are there to show, and once more when their jobs were read too. */
export const stepsOf = (syncs: readonly RepoSync[]): number =>
  answeredOf(syncs) + syncs.filter((s) => !s.syncing).length

/** The repositories GitHub refused before any of their runs were read. */
const lostOf = (syncs: readonly RepoSync[]): number =>
  syncs.filter((s) => s.problem !== undefined && neverRead(s)).length

/** When an answer on screen was asked for, and whether a newer one is on its way. */
export type Answer = { started: number; fetching: boolean }

/** All the answers a page shows: when the oldest and the newest of them were asked for, and whether a newer one is on its way. */
export type Answers = { oldest: number; newest: number; fetching: boolean }

export const answersOf = (answers: readonly Answer[]): Answers => {
  const starts = answers.map((a) => a.started)
  return {
    oldest: Math.min(...starts),
    newest: Math.max(...starts),
    fetching: answers.some((a) => a.fetching),
  }
}

/** How far the reading was when the pages were last told of it, with `shown` repositories to show. `again` says that they have to ask again; `after` is when the newest answer on screen was asked for if repositories were read since, null when the answers lack none; `blank` says that they lack every one. */
export type Told = {
  org: string
  answered: number
  shown: number
  steps: number
  again: boolean
  after: number | null
  blank: boolean
}

/** What was told before the first answer, on a server that had read nothing when the page was opened. */
export const toldNothing = (org: string): Told => ({
  org,
  answered: 0,
  shown: 0,
  steps: 0,
  again: false,
  after: null,
  blank: false,
})

/** Whether an answer on screen was asked for before the last repository was read. */
const isBehind = (told: Told, page: Answers): boolean =>
  told.after !== null && (page.oldest <= told.after || page.fetching)

/** What to tell the pages after the server's newest answer: the same object while neither it nor the answers on screen moved on, and nothing to ask again on the first answer for an organization. */
export const toldNext = (told: Told | null, org: string, syncs: readonly RepoSync[], page: Answers): Told => {
  const answered = answeredOf(syncs)
  const shown = answered - lostOf(syncs)
  const steps = stepsOf(syncs)
  if (told === null || told.org !== org) return { ...toldNothing(org), answered, shown, steps }
  const behind = isBehind(told, page)
  if (told.steps === steps)
    return behind || told.after === null ? told : { ...told, again: false, after: null, blank: false }
  return {
    org,
    answered,
    shown,
    steps,
    again: true,
    after: told.answered !== answered ? page.newest : behind ? told.after : null,
    blank: behind ? told.blank : told.shown === 0 && shown > 0,
  }
}

/** What an empty page may say: the reading itself, and past its end for as long as an answer on screen lacks what it read. */
export const pageRead = (
  read: FirstRead | null,
  told: Told | null,
  syncs: readonly RepoSync[],
  page: Answers,
): FirstRead | null => {
  if (told === null || syncs.length === 0 || !isBehind(told, page)) return read
  if (read) return { ...read, blank: read.blank || told.blank }
  return {
    state: 'reading',
    done: syncs.length,
    total: syncs.length,
    blank: told.blank,
    refusals: refusalsOf(syncs),
  }
}

/** The first reading still under way or refused as a whole, null once the pages can speak for themselves. Before the server's first answer it goes by what the configuration said. */
export const firstReadOf = ({ syncs, listing, unread, known }: Facts): FirstRead | null => {
  if (syncs === undefined)
    return unread
      ? { state: known === 0 ? 'listing' : 'reading', done: 0, total: known, blank: true, refusals: [] }
      : null
  const refusals = refusalsOf(syncs)
  const total = syncs.length
  const done = answeredOf(syncs)
  const lost = lostOf(syncs)
  const facts = { done, total, blank: done === lost, refusals }
  if (done < total) return { state: 'reading', ...facts }
  if (listing) return { state: 'listing', ...facts }
  return total > 0 && lost === total ? { state: 'refused', ...facts } : null
}

const MAX_NAMES = 2

const namesOf = (repos: readonly string[]): string => {
  const shown = repos.slice(0, MAX_NAMES)
  const more = repos.length - shown.length
  return more > 0 ? `${shown.join(', ')} and ${more} more` : shown.join(' and ')
}

const reasonOf = (problem: string, repos: readonly string[]): string => {
  const names = namesOf(repos)
  switch (problem) {
    case 'http_404':
      return `GitHub did not find ${names}, or your token cannot read ${repos.length === 1 ? 'it' : 'them'}.`
    case 'http_403':
      return `Your token is not allowed to read the Actions runs of ${names}.`
    case 'bad_credentials':
      return 'GitHub refused the token. It may have expired or been revoked.'
    case 'unreachable':
      return 'GitHub could not be reached from this machine.'
    default:
      return `GitHub answered ${problem.replace(/^http_/, 'with error ')} for ${names}.`
  }
}

/** One sentence per reason GitHub gave, naming the repositories it is about. */
export const refusalLines = (refusals: readonly Refusal[]): string[] => {
  const by = new Map<string, string[]>()
  for (const r of refusals) by.set(r.problem, [...(by.get(r.problem) ?? []), r.repo])
  return [...by].map(([problem, repos]) => reasonOf(problem, repos))
}

/** Whether a refusal is about the token or the network, and not about one repository. */
export const isConnectionProblem = (refusals: readonly Refusal[]): boolean =>
  refusals.some((r) => r.problem === 'bad_credentials' || r.problem === 'unreachable')

/** The short line of the top bar. */
export const firstReadShort = (read: FirstRead): string => {
  switch (read.state) {
    case 'listing':
      return 'Finding repos'
    case 'reading':
      return `Reading ${read.done} of ${read.total}`
    default:
      return 'Not read yet'
  }
}

/** What a page says in place of its data. */
export const firstReadText = (read: FirstRead): { title: string; why: string } => {
  switch (read.state) {
    case 'listing':
      return {
        title: 'Finding your repositories',
        why: 'Mitoshi is asking GitHub which repositories your token can read. This page fills in by itself.',
      }
    case 'reading':
      return {
        title: `Reading your ${read.total === 1 ? 'repository' : 'repositories'}`,
        why:
          read.total === 1
            ? 'Mitoshi is reading its runs from GitHub. This page fills in by itself.'
            : `${read.done} of ${plural(read.total, 'repository', 'repositories')} read from GitHub so far. This page fills in by itself.`,
      }
    default:
      return {
        title: read.total === 1 ? 'This repository was not read' : 'No repository was read',
        why: refusalLines(read.refusals).join(' '),
      }
  }
}

const Scope = createContext<FirstRead | null>(null)

/** Hands the state of the first reading to the pages that show what GitHub answered. */
export const FirstReadScope = Scope.Provider

/** The first reading, or null on a page that does not depend on it and once it is over. */
export const useFirstReadScope = (): FirstRead | null => useContext(Scope)
