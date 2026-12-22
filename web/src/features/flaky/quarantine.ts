import type { Quarantine } from './types'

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
