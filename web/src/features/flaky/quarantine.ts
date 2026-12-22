import type { Quarantine } from './types'

const DAY_MS = 86_400_000

/** A day as `15 Jan 2027`: an end is a date and not a moment, so every reader sees the day that was given. */
export const dayText = (iso: string): string => {
  const at = new Date(iso)
  return Number.isNaN(at.getTime())
    ? iso
    : at.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/** What a set aside test counts for, then who set it aside, until when and why. */
export const quarantineText = ({ actor, until, expired, reason }: Quarantine): string => {
  const by = actor ? ` by ${actor}` : ''
  const said = expired
    ? `Its quarantine ended${until ? ` on ${dayText(until)}` : ''}, so a failure counts again. It was set aside${by}.`
    : `A failure is shown and counts for nothing. Set aside${by}${until ? ` until ${dayText(until)}` : ' without an end'}.`
  return reason ? `${said} Reason: ${reason}` : said
}

/** How long a test may be set aside from the page, in days. */
export const terms = ['7', '30', '90', 'none'] as const

export type Term = (typeof terms)[number]

/** The first day on which a failure counts again, null for no end. */
export const endOf = (term: Term, now: number): string | null =>
  term === 'none' ? null : new Date((Math.floor(now / DAY_MS) + Number(term)) * DAY_MS).toISOString()

/** A term with the day it leads to. */
export const termText = (term: Term, now: number): string => {
  const end = endOf(term, now)
  return end ? `${dayText(end)}, in ${term} days` : 'No end'
}

/** Until when a test is set aside, in the few words of a row. */
export const endText = ({ until, expired }: Pick<Quarantine, 'until' | 'expired'>): string => {
  if (!until) return 'no end'
  return `${expired ? 'ended' : 'until'} ${dayText(until)}`
}

const oneLine = (text: string): string => text.replaceAll(/\s+/g, ' ').trim()

/** A test of a run as a quarantine names it: its file, class or package, and its titles on one line. */
export const quarantineTarget = (
  repo: string,
  test: { framework: string; spec: string; title_path: readonly string[] },
) => ({
  repo,
  suite: oneLine(test.spec),
  name: oneLine(test.title_path.join(' › ')),
  stack: test.framework,
})
