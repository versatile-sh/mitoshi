import type { CSSProperties } from 'react'
import { shortRepo } from '../../lib/repo'
import { emsOf, MONO_EM, widestOf } from '../../lib/textWidth'
import { standingOf } from './needs'
import type { PrSummary } from './types'

const TITLE = 0.875
const META = 0.75
const TAG = 0.6875
const TAG_ENDS = 1
const META_GAPS = 3.75
const PICTURE = 1.75

const titleOf = ({ title, number, author, branch, base }: PrSummary): number => {
  const code = `#${number}${branch}${base}`.length * MONO_EM
  return Math.max(TITLE * emsOf(title), META_GAPS + META * (code + emsOf(author)))
}

const stateOf = (p: PrSummary): number => {
  const { label, why } = standingOf(p)
  return Math.max(TAG_ENDS + TAG * emsOf(label), META * emsOf(why))
}

const repoOf = (repo: string, org: string): number => {
  const name = shortRepo(repo, org)
  return TITLE * emsOf(name) + (name === repo ? PICTURE : 0)
}

/** What the columns of a list need to show all that its pull requests say, which the grid gives them as far as there is room. Hand in all that are loaded, so that a search moves no column. */
export const columnsOf = (prs: readonly PrSummary[], org: string): CSSProperties => ({
  ['--pr-title' as string]: widestOf(prs, titleOf),
  ['--pr-state' as string]: widestOf(prs, stateOf),
  ['--pr-repo' as string]: widestOf(prs, (p) => repoOf(p.repo, org)),
})
