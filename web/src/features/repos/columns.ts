import type { CSSProperties } from 'react'
import { plural } from '../../lib/format'
import { shortRepo } from '../../lib/repo'
import { runName, runWorkflowLine } from '../../lib/runName'
import { emsOf, widestOf } from '../../lib/textWidth'
import { workflowOf } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import type { RepoCardData } from '../overview/types'
import { reasonParts } from './fleetRepos'
import { healthText } from './RepoHealth'

const NAME = 0.875
const UNDER = 0.75
const STAR = 1.75
const DOT = 1
const ICON = 1.5
const LONGEST_AGE_MS = 59 * 60_000
const LONGEST_AGE = '59 min ago'

const nameOf = ({ repo, open_prs }: RepoCardData, org: string): number =>
  STAR + Math.max(NAME * emsOf(shortRepo(repo, org)), UNDER * emsOf(plural(open_prs, 'open PR')))

const reasonOf = (card: RepoCardData, whole: boolean): number => {
  const { who, what, where, more } = reasonParts(card, Date.parse(card.reason?.since ?? '') + LONGEST_AGE_MS)
  const reason = `${who} ${what}${where}${whole ? more : ''}`
  return Math.max(DOT + NAME * emsOf(healthText[card.health].label), UNDER * emsOf(reason))
}

const lastOf = (run: RunSummary | undefined): number => {
  if (!run) return 0
  const under = [LONGEST_AGE, runWorkflowLine(run) ? workflowOf(run.workflow) : '', run.branch]
  return ICON + Math.max(NAME * emsOf(runName(run)), UNDER * emsOf(under.filter(Boolean).join(' · ')))
}

/** What the columns of the list need to show all that its repositories say, which the grid gives them as far as there is room.
 * Hand in all of them, so that a search moves no column; the time that goes by moves none either. */
export const repoColumns = (cards: readonly RepoCardData[], org: string): CSSProperties => ({
  ['--rl-names' as string]: widestOf(cards, (card) => nameOf(card, org)),
  ['--rl-reasons' as string]: widestOf(cards, (card) => reasonOf(card, true)),
  ['--rl-short-reasons' as string]: widestOf(cards, (card) => reasonOf(card, false)),
  ['--rl-titles' as string]: widestOf(cards, (card) => lastOf(card.last_run)),
})
