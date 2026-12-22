import { relative } from '../../lib/format'

/** How long ago something was, for a sentence: it never breaks between the figure and its unit. */
export const ago = (iso: string, now: number): string => relative(iso, now).replaceAll(' ', '\u00a0')
