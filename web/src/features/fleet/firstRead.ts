import { createContext, useContext } from 'react'
import { count, hhmm, plural } from '../../lib/format'
import { ownerOf } from '../../lib/repo'
import type { RepoSync } from '../../model/types'
import { haltOf, type Halt } from './budget'

/** A repository GitHub did not let Mitoshi read, and the name the server gives the reason. `allow` is the page of GitHub on which a person lets the token in, `words` what GitHub itself said to a refusal without a name of its own. */
export type Refusal = { repo: string; problem: string; allow?: string; words?: string }

/** Where the first reading of the followed repositories is: asking GitHub which ones there are, reading them, held back by `halt`, or refused for every one. `done` of `total` have answered; `blank` says that nothing can be shown yet. */
export type FirstRead = {
  done: number
  total: number
  blank: boolean
  refusals: Refusal[]
} & ({ state: 'listing' | 'reading' | 'refused' } | { state: 'paused'; halt: Halt })

type Facts = {
  syncs: readonly RepoSync[] | undefined
  listing: boolean
  unread: boolean
  known: number
}

const neverRead = (s: RepoSync): boolean => s.stored === 0 && s.synced_at === null

const isHeld = (s: RepoSync): boolean => !s.syncing && s.problem === undefined && haltOf([s]) !== null

const waits = (s: RepoSync): boolean => neverRead(s) && (s.syncing || isHeld(s))

/** What holds the first reading back, null while any repository is being read. */
const heldBy = (syncs: readonly RepoSync[]): Halt | null => {
  const left = syncs.filter(waits)
  return left.some((s) => s.syncing) ? null : haltOf(left)
}

/** The repositories when GitHub has no run of any of them; null as long as one has a run, is still being read or could not be read. */
export const neverRan = (syncs: readonly RepoSync[] | undefined): string[] | null =>
  syncs?.length && syncs.every((s) => s.stored === 0 && !s.syncing && !s.problem && !s.stale)
    ? syncs.map((s) => s.repo)
    : null

/** The repositories whose last reading GitHub refused. */
export const refusalsOf = (syncs: readonly RepoSync[] | undefined): Refusal[] =>
  (syncs ?? []).flatMap((s) =>
    s.problem
      ? [
          {
            repo: s.repo,
            problem: s.problem,
            ...(s.allow_url ? { allow: s.allow_url } : {}),
            ...(s.words ? { words: s.words } : {}),
          },
        ]
      : [],
  )

/** How many repositories need no first reading any more, whatever its outcome. */
export const answeredOf = (syncs: readonly RepoSync[]): number => syncs.filter((s) => !waits(s)).length

/** How far a reading is: a repository counts once when its runs are there to show, and once more when their jobs were read too. */
export const stepsOf = (syncs: readonly RepoSync[]): number =>
  answeredOf(syncs) + syncs.filter((s) => !s.syncing).length

/** The repositories GitHub refused before any of their runs were read. */
const lostOf = (syncs: readonly RepoSync[]): number =>
  syncs.filter((s) => s.problem !== undefined && neverRead(s)).length

/** When an answer on screen was asked for, whether a newer one is on its way, and whether it has something of a repository to show. */
export type Answer = { started: number; fetching: boolean; holds: boolean }

/** An answer that a page needs and nobody has asked for yet. */
export const NOT_ASKED: Answer = { started: 0, fetching: false, holds: false }

/** All the answers a page shows: when the oldest and the newest of them were asked for, whether a newer one is on its way, and whether each has something to show. */
export type Answers = { oldest: number; newest: number; fetching: boolean; hold: boolean }

export const answersOf = (answers: readonly Answer[]): Answers => {
  const starts = answers.map((a) => a.started)
  return {
    oldest: Math.min(...starts),
    newest: Math.max(...starts),
    fetching: answers.some((a) => a.fetching),
    hold: answers.every((a) => a.holds),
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

/** What to tell the pages after the server's newest answer: the same object while neither it nor the answers on screen moved on, and nothing to ask again on the first answer for an organization, unless the list of repositories has only just named it. */
export const toldNext = (last: Told | null, org: string, syncs: readonly RepoSync[], page: Answers): Told => {
  const told = last?.org === '' && org !== '' ? toldNothing(org) : last
  const answered = answeredOf(syncs)
  const shown = answered - lostOf(syncs)
  const steps = stepsOf(syncs)
  if (told === null || told.org !== org) return { ...toldNothing(org), answered, shown, steps }
  const behind = isBehind(told, page)
  if (told.steps === steps) {
    if (behind) return told.blank && page.hold ? { ...told, again: false, blank: false } : told
    return told.after === null ? told : { ...told, again: false, after: null, blank: false }
  }
  return {
    org,
    answered,
    shown,
    steps,
    again: true,
    after: told.answered !== answered ? page.newest : behind ? told.after : null,
    blank: !page.hold && (behind ? told.blank : told.shown === 0 && shown > 0),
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
  const halt = heldBy(syncs)
  if (halt) return { state: 'paused', halt, ...facts }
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

const ownersOf = (repos: readonly string[]): string => namesOf([...new Set(repos.map(ownerOf))])

const reasonOf = (problem: string, repos: readonly string[], words: string): string => {
  const names = namesOf(repos)
  switch (problem) {
    case 'http_404':
      return `GitHub did not find ${names}, or your token cannot read ${repos.length === 1 ? 'it' : 'them'}.`
    case 'no_permission':
      return `The token is not allowed to read the Actions runs of ${names}. Give it the right to read Actions, then try again.`
    case 'sso_required':
      return `The single sign-on (SSO) of ${ownersOf(repos)} has not let the token in yet. Allow it on GitHub, then try again.`
    case 'http_403':
      return `GitHub does not let the token read the Actions runs of ${names}.${words ? ` It says: ${words}` : ''}`
    case 'bad_credentials':
      return 'GitHub refused the token. It may have expired or been revoked.'
    case 'unreachable':
      return 'GitHub did not answer in time, or could not be reached from this server. Mitoshi keeps trying.'
    default:
      return `GitHub answered ${problem.replace(/^http_/, 'with error ')} for ${names}.`
  }
}

/** One sentence per reason GitHub gave, naming the repositories it is about. */
export const refusalLines = (refusals: readonly Refusal[]): string[] => {
  const by = new Map<string, Refusal[]>()
  for (const r of refusals) {
    const key = `${r.problem} ${r.words ?? ''}`
    by.set(key, [...(by.get(key) ?? []), r])
  }
  return [...by.values()].map((same) =>
    reasonOf(
      same[0]?.problem ?? '',
      same.map((r) => r.repo),
      same[0]?.words ?? '',
    ),
  )
}

/** Whether a refusal is about the token or the network, and not about one repository. */
export const isConnectionProblem = (refusals: readonly Refusal[]): boolean =>
  refusals.some((r) => r.problem === 'bad_credentials' || r.problem === 'unreachable')

/** The chapter of the guides about an organization whose single sign-on has to let the token in. */
export const SIGN_ON_GUIDE = {
  guide: '13-troubleshooting',
  anchor: 'the-single-sign-on-of-an-organization',
} as const

/** Where the way out of a refusal leads: to a page of GitHub, to a chapter of the guides, or to a page of the settings. */
export type WayOut =
  | { kind: 'github'; to: string; label: string }
  | { kind: 'guide'; guide: string; anchor: string; label: string }
  | { kind: 'settings'; tab: 'tokens' | 'general'; label: string }

/** The one thing to do about what GitHub refused. `tokens` is the page of GitHub that lists the tokens of a person, empty when it is not theirs to change. */
export const wayOut = (refusals: readonly Refusal[], tokens: string): WayOut => {
  if (isConnectionProblem(refusals))
    return { kind: 'settings', tab: 'tokens', label: 'Check the GitHub connection' }
  const signOn = refusals.filter((r) => r.problem === 'sso_required')
  const allow = signOn.find((r) => r.allow)?.allow
  if (allow) return { kind: 'github', to: allow, label: 'Allow the token on GitHub' }
  if (signOn.length > 0) return { kind: 'guide', ...SIGN_ON_GUIDE, label: 'How to allow the token' }
  if (tokens && refusals.some((r) => r.problem === 'no_permission'))
    return { kind: 'github', to: tokens, label: 'Change the token on GitHub' }
  return { kind: 'settings', tab: 'general', label: 'Change the followed repositories' }
}

/** The title of the panel in place of a page: a GitHub that gave no answer refused nothing. */
export const firstReadPanel = ({ state, refusals }: FirstRead): string => {
  if (state === 'paused') return 'First reading paused'
  if (state !== 'refused') return 'First reading'
  return refusals.every((r) => r.problem === 'unreachable') ? 'No answer from GitHub' : 'GitHub refused'
}

/** The short line of the top bar. */
export const firstReadShort = (read: FirstRead): string => {
  switch (read.state) {
    case 'listing':
      return 'Finding repos'
    case 'reading':
      return `Reading ${count(read.done)} of ${count(read.total)}`
    case 'paused':
      return `Paused until ${hhmm(read.halt.until)}`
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
            : `${count(read.done)} of ${plural(read.total, 'repository', 'repositories')} read from GitHub so far. This page fills in by itself.`,
      }
    case 'paused':
      return {
        title:
          read.total === 1
            ? 'This repository is not read yet'
            : `${read.done} of ${plural(read.total, 'repository', 'repositories')} read`,
        why:
          read.halt.kind === 'rate_limit'
            ? `GitHub takes no more requests until ${hhmm(read.halt.until)}. The reading goes on by itself then.`
            : `Mitoshi spent its share of your GitHub limit. The reading goes on by itself at ${hhmm(read.halt.until)}.`,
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

const Idle = createContext<readonly string[] | null>(null)

/** Hands the repositories on the page to its panels when GitHub has no run of any of them. */
export const IdleScope = Idle.Provider

/** The repositories on the page when GitHub has no run of any of them, which no time range changes; null otherwise. */
export const useIdleRepos = (): readonly string[] | null => useContext(Idle)
