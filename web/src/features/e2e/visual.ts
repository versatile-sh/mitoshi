import { splitMedia, type Comparison } from './derive'
import type { E2EAttempt, E2EMedia, Framework } from './types'

/** What the comparison plugins of Cypress say when two pictures differ, and the folder each one writes them to. */
const checks: readonly { error: RegExp; folder: string }[] = [
  { error: /different (?:from|than) saved snapshot|__diff_output__/, folder: 'cypress/snapshots' },
  { error: /' image is different/, folder: 'cypress/snapshots' },
  { error: /Image difference greater than threshold/, folder: 'cypress-image-diff-screenshots' },
  {
    error: /Image diff factor \([^)]*\) is bigger than maximum threshold/,
    folder: 'the __image_snapshots__ folders beside the specs',
  },
]

const folderOf = (a: E2EAttempt): string | null =>
  checks.find((c) => a.errors.some((e) => c.error.test(e.message)))?.folder ?? null

export type Visual = { list: Comparison[]; note: string }

const NOT_KNOWN = 'The report does not say which test of this file made these pictures.'

/** The comparisons to show for an attempt, and what to say about them. Its own come first; then those of its file whose test is not known, when it failed on a picture or gives no reason; then the folder to upload, when Cypress failed on a picture that is nowhere. */
export const visualOf = (tool: Framework, a: E2EAttempt, specMedia: readonly E2EMedia[]): Visual => {
  const own = splitMedia(a.media).comparisons
  if (own.length > 0 || tool !== 'cypress' || a.status !== 'failed') return { list: own, note: '' }
  const folder = folderOf(a)
  const shared = folder !== null || a.errors.length === 0 ? splitMedia(specMedia).comparisons : []
  if (shared.length > 0) return { list: shared, note: NOT_KNOWN }
  return {
    list: [],
    note:
      folder === null
        ? ''
        : `The pictures of this check are not in the artifacts of the run. Upload ${folder} with the results.`,
  }
}

const plain = (s: string): string => s.replace(/ #\d+$/, '').replace(/[^\p{L}\p{N}]/gu, '')

/** The name of a compared picture, or nothing when it only repeats the title of its test. */
export const pictureName = (id: string, titles: readonly string[]): string =>
  plain(titles.join('')).endsWith(plain(id)) ? '' : id
